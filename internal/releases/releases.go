// Package releases lists the released versions of a package, from the public registry of its
// ecosystem.
package releases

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
	"strings"
	"time"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// The list of a package with thousands of versions takes a few MiB.
const maxAnswer = 32 << 20

// A module does not have more major versions than this ahead of the one in use.
const maxMajors = 20

var errUnknown = errors.New("the registry does not know it")

type Client struct {
	http      *http.Client
	goProxy   string
	npm       string
	pypi      string
	packagist string
	goDev     string
}

func New() Client {
	return Client{
		http:      &http.Client{Timeout: 30 * time.Second},
		goProxy:   "https://proxy.golang.org",
		npm:       "https://registry.npmjs.org",
		pypi:      "https://pypi.org/pypi",
		packagist: "https://repo.packagist.org/p2",
		goDev:     "https://go.dev",
	}
}

// Go lists the versions of a module, also those of its later major versions,
// which are modules of their own.
func (c Client) Go(ctx context.Context, path string) ([]string, error) {
	versions, err := c.module(ctx, path)
	if err != nil {
		return nil, err
	}

	for _, later := range laterMajors(path) {
		found, err := c.module(ctx, later)
		if errors.Is(err, errUnknown) || (err == nil && len(found) == 0) {
			break
		}
		if err != nil {
			return nil, err
		}
		versions = append(versions, found...)
	}

	return versions, nil
}

func (c Client) module(ctx context.Context, path string) ([]string, error) {
	escaped, err := module.EscapePath(path)
	if err != nil {
		return nil, err
	}
	list, err := c.get(ctx, c.goProxy+"/"+escaped+"/@v/list")
	if err != nil {
		return nil, err
	}

	return strings.Fields(string(list)), nil
}

// gopkg.in ends a path with .v3, everything else with /v3.
var majorSuffix = regexp.MustCompile(`^(.*?)(/v|\.v)(\d+)$`)

// laterMajors are the paths that the next major versions of a module would have.
func laterMajors(path string) []string {
	base, separator, major := path, "/v", 1
	if match := majorSuffix.FindStringSubmatch(path); match != nil {
		base, separator = match[1], match[2]
		major, _ = strconv.Atoi(match[3])
	}

	var paths []string
	for next := major + 1; next <= major+maxMajors; next++ {
		paths = append(paths, base+separator+strconv.Itoa(next))
	}

	return paths
}

// Npm lists the versions of a package up to the one that gets installed by default. Newer
// numbers are often trials under another name, and deprecated ones are not to be offered.
func (c Client) Npm(ctx context.Context, name string) ([]string, error) {
	// The short form of the answer.
	body, err := c.get(ctx, c.npm+"/"+url.PathEscape(name), "Accept", "application/vnd.npm.install-v1+json")
	if err != nil {
		return nil, err
	}

	var listed struct {
		Tags     struct{ Latest string } `json:"dist-tags"`
		Versions map[string]struct{ Deprecated any }
	}
	if err := json.Unmarshal(body, &listed); err != nil {
		return nil, err
	}

	var versions []string
	for version, details := range listed.Versions {
		if details.Deprecated == nil && semver.Compare("v"+version, "v"+listed.Tags.Latest) <= 0 {
			versions = append(versions, version)
		}
	}
	slices.Sort(versions)

	return versions, nil
}

// Pypi lists the versions of a Python package that still have files to install.
func (c Client) Pypi(ctx context.Context, name string) ([]string, error) {
	body, err := c.get(ctx, c.pypi+"/"+url.PathEscape(name)+"/json")
	if err != nil {
		return nil, err
	}

	var listed struct {
		Releases map[string][]struct{ Yanked bool }
	}
	if err := json.Unmarshal(body, &listed); err != nil {
		return nil, err
	}

	var versions []string
	for version, files := range listed.Releases {
		if slices.ContainsFunc(files, func(file struct{ Yanked bool }) bool { return !file.Yanked }) {
			versions = append(versions, version)
		}
	}
	slices.Sort(versions)

	return versions, nil
}

// Packagist lists the versions of a PHP package.
func (c Client) Packagist(ctx context.Context, name string) ([]string, error) {
	vendor, project, _ := strings.Cut(strings.ToLower(name), "/")
	body, err := c.get(ctx, c.packagist+"/"+url.PathEscape(vendor)+"/"+url.PathEscape(project)+".json")
	if err != nil {
		return nil, err
	}

	var listed struct {
		Packages map[string][]struct{ Version string }
	}
	if err := json.Unmarshal(body, &listed); err != nil {
		return nil, err
	}

	var versions []string
	for _, release := range listed.Packages[vendor+"/"+project] {
		versions = append(versions, release.Version)
	}

	return versions, nil
}

// GoItself lists the stable releases of Go, without the "go" in front of them.
func (c Client) GoItself(ctx context.Context) ([]string, error) {
	body, err := c.get(ctx, c.goDev+"/dl/?mode=json&include=all")
	if err != nil {
		return nil, err
	}

	var releases []struct {
		Version string
		Stable  bool
	}
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, err
	}

	var versions []string
	for _, release := range releases {
		if release.Stable {
			versions = append(versions, strings.TrimPrefix(release.Version, "go"))
		}
	}

	return versions, nil
}

func (c Client) get(ctx context.Context, address string, header ...string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if len(header) == 2 {
		request.Header.Set(header[0], header[1])
	}

	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
		return io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	case http.StatusNotFound, http.StatusGone:
		return nil, errUnknown
	}

	return nil, fmt.Errorf("unexpected status: %s", response.Status)
}
