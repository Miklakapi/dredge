// Package icons keeps a picture of every app, given by the user or taken from the
// dashboard-icons collection.
package icons

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const source = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/"

// The collection grows, so a missing icon is looked for again after this long.
const retryAfter = 7 * 24 * time.Hour

// A name becomes a file and a part of an address, so it cannot lead elsewhere.
var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

type Icons struct {
	dir    string
	source string
	http   *http.Client
}

func New(dir string) Icons {
	return Icons{dir: dir, source: source, http: &http.Client{Timeout: 10 * time.Second}}
}

// Fetch downloads the icon of an app, unless it is already known.
func (i Icons) Fetch(ctx context.Context, app string, images []string) error {
	if i.known(app) {
		return nil
	}

	return i.Refresh(ctx, app, images)
}

// Refresh downloads the icon again. The collection is asked for one name after another,
// see candidates. A picture of the user needs none of this.
func (i Icons) Refresh(ctx context.Context, app string, images []string) error {
	if !validName.MatchString(app) || i.uploaded(app) {
		return nil
	}

	var icon []byte
	for _, name := range candidates(app, images) {
		var err error
		if icon, err = i.download(ctx, name); err != nil {
			return err
		}
		if icon != nil {
			break
		}
	}

	if err := os.MkdirAll(i.dir, 0o755); err != nil {
		return err
	}

	// An empty file remembers that there is no icon.
	return os.WriteFile(i.file(app), icon, 0o644)
}

// Read returns the picture of an app, an SVG or a PNG, or fs.ErrNotExist when it has none.
func (i Icons) Read(app string) ([]byte, error) {
	if !appName.MatchString(app) {
		return nil, fs.ErrNotExist
	}

	custom, err := os.ReadFile(i.customFile(app))
	if !errors.Is(err, fs.ErrNotExist) {
		return custom, err
	}
	if !validName.MatchString(app) {
		return nil, fs.ErrNotExist
	}

	icon, err := os.ReadFile(i.file(app))
	if err == nil && len(icon) == 0 {
		return nil, fs.ErrNotExist
	}

	return icon, err
}

func (i Icons) known(app string) bool {
	info, err := os.Stat(i.file(app))

	return err == nil && (info.Size() > 0 || time.Since(info.ModTime()) < retryAfter)
}

func (i Icons) file(app string) string {
	return filepath.Join(i.dir, app+".svg")
}

// download returns nothing when the collection has no such icon.
func (i Icons) download(ctx context.Context, name string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, i.source+name+".svg", nil)
	if err != nil {
		return nil, err
	}

	response, err := i.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
		icon, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if len(icon) == 0 {
			err = errors.Join(err, fmt.Errorf("%s: empty icon", name))
		}
		return icon, err
	// jsDelivr may refuse instead of not finding, when the file is not in its cache.
	case http.StatusNotFound, http.StatusForbidden:
		return nil, nil
	default:
		return nil, fmt.Errorf("%s: unexpected status: %s", name, response.Status)
	}
}

// candidates returns what the icon may be called: the name of the app, then the names of
// its images (ghcr.io/immich-app/immich-server:v2 is immich-server), then the same names
// without their last words (omada-controller is omada).
func candidates(app string, images []string) []string {
	names := []string{app}
	for _, image := range images {
		image, _, _ = strings.Cut(image, "@")
		name, _, _ := strings.Cut(path.Base(image), ":")
		names = append(names, name)
	}

	var shortened []string
	for _, name := range names {
		shortened = append(shortened, prefixes(name)...)
	}

	var valid []string
	for _, name := range slices.Concat(names, shortened) {
		// The collection separates words with hyphens.
		name = strings.ReplaceAll(name, "_", "-")
		name = cmp.Or(aliases[name], name)
		if validName.MatchString(name) && !slices.Contains(valid, name) {
			valid = append(valid, name)
		}
	}

	return valid
}

// prefixes turns gitea-act-runner into gitea-act and gitea.
func prefixes(name string) []string {
	words := strings.Split(strings.ReplaceAll(name, "_", "-"), "-")

	var shorter []string
	for count := len(words) - 1; count > 0; count-- {
		shorter = append(shorter, strings.Join(words[:count], "-"))
	}

	return shorter
}
