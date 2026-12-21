// Package registry lists the tags of an image in its registry, without logging in.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/Miklakapi/dredge/internal/imageref"
)

const (
	pageSize = 1000
	maxPages = 60 // A repository with more tags than this is not worth the requests.

	// A registry that wants a pause is asked again this many times.
	maxRetries   = 3
	defaultPause = 5 * time.Second

	// A page of 1000 tags takes a few hundred KiB.
	maxAnswer = 8 << 20
)

// Docker Hub keeps its API apart from the name that images are referred to by.
var hubAPI = map[string]string{"docker.io": "registry-1.docker.io"}

var errTooManyTags = errors.New("too many tags")

var challengeParameter = regexp.MustCompile(`(\w+)="([^"]*)"`)

type Client struct {
	http          *http.Client
	scheme        string
	chronological []string      // Registries that list the tags in the order they were pushed.
	longestPause  time.Duration // The longest wait that a registry can ask for.
}

func New() Client {
	return Client{
		http:          &http.Client{Timeout: 30 * time.Second},
		scheme:        "https",
		chronological: []string{"ghcr.io"},
		longestPause:  30 * time.Second,
	}
}

// Tags of the repository, in no particular order.
//
// A repository with more than a page of tags is listed from the current one onwards, when the
// registry lists them by time. That finds everything pushed later, in a request or two, but not
// a backport of an older version that was pushed before the current tag.
func (c Client) Tags(ctx context.Context, ref imageref.Ref) ([]string, error) {
	return c.list(ctx, ref, "")
}

// list follows the pages, after the given tag when there is one.
func (c Client) list(ctx context.Context, ref imageref.Ref, after string) ([]string, error) {
	host := hubAPI[ref.Registry]
	if host == "" {
		host = ref.Registry
	}

	next := fmt.Sprintf("%s://%s/v2/%s/tags/list?n=%d", c.scheme, host, ref.Repository, pageSize)
	if after != "" {
		next += "&last=" + url.QueryEscape(after)
	}
	var tags []string
	var token string

	for page := 0; next != ""; page++ {
		if page == maxPages {
			return nil, fmt.Errorf("registry %s: %w (more than %d)", ref.Registry, errTooManyTags, maxPages*pageSize)
		}

		var err error
		var listed []string
		listed, next, token, err = c.page(ctx, next, token)
		if err != nil {
			return nil, fmt.Errorf("registry %s: %w", ref.Registry, err)
		}
		tags = append(tags, listed...)

		if page == 0 && next != "" && after == "" && ref.Tag != "" && slices.Contains(c.chronological, ref.Registry) {
			return c.list(ctx, ref, ref.Tag)
		}
	}

	return tags, nil
}

// page asks for one page, and for a token first when the registry wants one.
// It returns the token too, so the next pages do not ask again.
func (c Client) page(ctx context.Context, address, token string) (tags []string, next, usedToken string, err error) {
	response, err := c.get(ctx, address, token)
	if err != nil {
		return nil, "", "", err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized && token == "" {
		token, err = c.token(ctx, response.Header.Get("WWW-Authenticate"))
		if err != nil {
			return nil, "", "", err
		}
		response.Body.Close()

		return c.page(ctx, address, token)
	}
	if response.StatusCode != http.StatusOK {
		return nil, "", "", fmt.Errorf("unexpected status: %s", response.Status)
	}

	var body struct{ Tags []string }
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&body); err != nil {
		return nil, "", "", err
	}

	next, err = nextPage(response)
	if err != nil {
		return nil, "", "", err
	}

	return body.Tags, next, token, nil
}

// token is the anonymous one that the registry's challenge points to.
func (c Client) token(ctx context.Context, challenge string) (string, error) {
	parameters := map[string]string{}
	for _, match := range challengeParameter.FindAllStringSubmatch(challenge, -1) {
		parameters[match[1]] = match[2]
	}
	if parameters["realm"] == "" {
		return "", fmt.Errorf("it asks for a login: %q", challenge)
	}

	// The registry names the place of the token, which may be another host, but not an unsafe one.
	realm, err := url.Parse(parameters["realm"])
	if err != nil || realm.Scheme != c.scheme {
		return "", fmt.Errorf("the token is offered at %q, not over %s", parameters["realm"], c.scheme)
	}

	query := url.Values{"service": {parameters["service"]}, "scope": {parameters["scope"]}}
	response, err := c.get(ctx, parameters["realm"]+"?"+query.Encode(), "")
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("no token: %s", response.Status)
	}

	var body struct{ Token string }
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&body); err != nil {
		return "", err
	}

	return body.Token, nil
}

// get asks again after the pause that a registry asks for, when it says that it was asked too often.
func (c Client) get(ctx context.Context, address, token string) (*http.Response, error) {
	for retry := 0; ; retry++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return nil, err
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}

		response, err := c.http.Do(request)
		if err != nil || response.StatusCode != http.StatusTooManyRequests || retry == maxRetries {
			return response, err
		}

		pause := c.pause(response)
		response.Body.Close()

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(pause):
		}
	}
}

// pause is what the registry asks for in seconds, not longer than the longest one.
func (c Client) pause(response *http.Response) time.Duration {
	pause := defaultPause
	if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds >= 0 {
		pause = time.Duration(seconds) * time.Second
	}

	return min(pause, c.longestPause)
}

var nextLink = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// nextPage is empty on the last page. The link may be relative to the registry, but it must not
// lead elsewhere, as the token goes with it.
func nextPage(response *http.Response) (string, error) {
	match := nextLink.FindStringSubmatch(response.Header.Get("Link"))
	if match == nil {
		return "", nil
	}

	asked := response.Request.URL
	next, err := asked.Parse(match[1])
	if err != nil || next.Scheme != asked.Scheme || next.Host != asked.Host {
		return "", fmt.Errorf("the next page is offered at %q, not at %s", match[1], asked.Host)
	}

	return next.String(), nil
}
