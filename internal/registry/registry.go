// Package registry lists the tags of an image in its registry, without logging in.
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/Miklakapi/dredge/internal/imageref"
)

const (
	pageSize = 1000
	maxPages = 60 // A repository with more tags than this is not worth the requests.
)

// Docker Hub keeps its API apart from the name that images are referred to by.
var hubAPI = map[string]string{"docker.io": "registry-1.docker.io"}

var challengeParameter = regexp.MustCompile(`(\w+)="([^"]*)"`)

type Client struct {
	http   *http.Client
	scheme string
}

func New() Client {
	return Client{http: &http.Client{Timeout: 30 * time.Second}, scheme: "https"}
}

// Tags of the repository, in no particular order.
func (c Client) Tags(ctx context.Context, ref imageref.Ref) ([]string, error) {
	host := hubAPI[ref.Registry]
	if host == "" {
		host = ref.Registry
	}

	next := fmt.Sprintf("%s://%s/v2/%s/tags/list?n=%d", c.scheme, host, ref.Repository, pageSize)
	var tags []string
	var token string

	for page := 0; next != ""; page++ {
		if page == maxPages {
			return nil, fmt.Errorf("registry %s: more than %d tags", ref.Registry, maxPages*pageSize)
		}

		var err error
		var listed []string
		listed, next, token, err = c.page(ctx, next, token)
		if err != nil {
			return nil, fmt.Errorf("registry %s: %w", ref.Registry, err)
		}
		tags = append(tags, listed...)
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
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return nil, "", "", err
	}

	return body.Tags, nextPage(response), token, nil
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
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return "", err
	}

	return body.Token, nil
}

func (c Client) get(ctx context.Context, address, token string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	return c.http.Do(request)
}

var nextLink = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// nextPage is empty on the last page. The link may be relative to the registry.
func nextPage(response *http.Response) string {
	match := nextLink.FindStringSubmatch(response.Header.Get("Link"))
	if match == nil {
		return ""
	}

	next, err := response.Request.URL.Parse(match[1])
	if err != nil {
		return ""
	}

	return next.String()
}
