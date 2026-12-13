package icons

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestFetch(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.URL.Path != "/nginx-proxy-manager.svg" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("<svg/>"))
	}))
	defer server.Close()

	icons := New(t.TempDir())
	icons.source = server.URL + "/"

	fetch := func(app string, images ...string) {
		t.Helper()
		if err := icons.Fetch(context.Background(), app, images); err != nil {
			t.Fatal(err)
		}
	}

	for range 2 {
		fetch("proxy", "jc21/nginx_proxy_manager:2.17")
		fetch("unknown")
		fetch("../escape")
	}

	want := []string{"/proxy.svg", "/nginx-proxy-manager.svg", "/unknown.svg"}
	if !slices.Equal(asked, want) {
		t.Errorf("asked = %v, want %v", asked, want)
	}
	if icon, err := icons.Read("proxy"); err != nil || string(icon) != "<svg/>" {
		t.Errorf("proxy = %q, %v", icon, err)
	}
	for _, app := range []string{"unknown", "never-fetched", "../escape"} {
		if _, err := icons.Read(app); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %v", app, err)
		}
	}
}

func TestUnreachableCollectionIsNotRemembered(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()

	icons := New(t.TempDir())
	icons.source = server.URL + "/"

	if err := icons.Fetch(context.Background(), "proxy", nil); err == nil {
		t.Fatal("no error")
	}
	if icons.known("proxy") {
		t.Error("remembered as missing")
	}
}
