package releases

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func client(t *testing.T, answers map[string]string) Client {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, known := answers[r.URL.EscapedPath()]
		if !known {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)

	return Client{http: server.Client(), goProxy: server.URL, npm: server.URL, pypi: server.URL, packagist: server.URL, goDev: server.URL}
}

func TestGoIncludesLaterMajorVersions(t *testing.T) {
	c := client(t, map[string]string{
		"/github.com/!me/lib/@v/list":    "v1.0.0\nv1.1.0\n",
		"/github.com/!me/lib/v2/@v/list": "v2.0.0\n",
		"/gopkg.in/yaml.v2/@v/list":      "v2.4.0\n",
		"/gopkg.in/yaml.v3/@v/list":      "v3.0.1\n",
	})

	for path, want := range map[string][]string{
		"github.com/Me/lib": {"v1.0.0", "v1.1.0", "v2.0.0"},
		"gopkg.in/yaml.v2":  {"v2.4.0", "v3.0.1"},
	} {
		if got, err := c.Go(t.Context(), path); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v, error = %v", path, got, err)
		}
	}
	if _, err := c.Go(t.Context(), "example.com/none"); err == nil {
		t.Error("an unknown module has no versions and no error")
	}
}

func TestNpmOffersWhatGetsInstalled(t *testing.T) {
	c := client(t, map[string]string{"/@vue%2Fcli": `{"dist-tags": {"latest": "5.0.8"},
		"versions": {"4.0.0": {}, "5.0.7": {"deprecated": "broken"}, "5.0.8": {}, "6.0.0": {}}}`})

	got, err := c.Npm(t.Context(), "@vue/cli")
	if want := []string{"4.0.0", "5.0.8"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("%v, error = %v", got, err)
	}
}

func TestPypiLeavesOutWhatWasPulled(t *testing.T) {
	c := client(t, map[string]string{"/flask/json": `{"releases": {"1.0": [{"yanked": false}], "1.1": [{"yanked": true}], "1.2": []}}`})

	if got, err := c.Pypi(t.Context(), "flask"); err != nil || !slices.Equal(got, []string{"1.0"}) {
		t.Errorf("%v, error = %v", got, err)
	}
}

func TestPackagist(t *testing.T) {
	c := client(t, map[string]string{"/monolog/monolog.json": `{"packages": {"monolog/monolog": [{"version": "3.1.0"}, {"version": "3.0.0"}]}}`})

	if got, err := c.Packagist(t.Context(), "Monolog/monolog"); err != nil || !slices.Equal(got, []string{"3.1.0", "3.0.0"}) {
		t.Errorf("%v, error = %v", got, err)
	}
}

func TestGoItselfOffersStableReleases(t *testing.T) {
	c := client(t, map[string]string{"/dl/": `[{"version": "go1.28rc1", "stable": false}, {"version": "go1.27.5", "stable": true}]`})

	if got, err := c.GoItself(t.Context()); err != nil || !slices.Equal(got, []string{"1.27.5"}) {
		t.Errorf("%v, error = %v", got, err)
	}
}
