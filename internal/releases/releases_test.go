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

	return Client{http: server.Client(), goProxy: server.URL, npm: server.URL}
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
