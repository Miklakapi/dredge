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

func TestCandidates(t *testing.T) {
	got := candidates("pihole", []string{"ghcr.io/pi-hole/pihole:2026.11.0@sha256:66c7", "gitea/act_runner"})

	if want := []string{"pi-hole", "act-runner", "act"}; !slices.Equal(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}
}

func TestRefusedNameDoesNotStopTheSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/second.svg" {
			http.Error(w, "Package size exceeded", http.StatusForbidden)
			return
		}
		w.Write([]byte("<svg/>"))
	}))
	defer server.Close()

	icons := New(t.TempDir())
	icons.source = server.URL + "/"

	if err := icons.Fetch(context.Background(), "first", []string{"second:1"}); err != nil {
		t.Fatal(err)
	}
	if icon, err := icons.Read("first"); err != nil || string(icon) != "<svg/>" {
		t.Errorf("icon = %q, %v", icon, err)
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

func TestUploadedIconWins(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		w.Write([]byte("downloaded"))
	}))
	defer server.Close()

	icons := New(t.TempDir())
	icons.source = server.URL + "/"

	read := func(app string) string {
		icon, _ := icons.Read(app)
		return string(icon)
	}

	if err := icons.Upload("Bridge", []byte("own")); err != nil {
		t.Fatal(err)
	}
	if err := icons.Upload("proxy", []byte("own")); err != nil {
		t.Fatal(err)
	}
	if err := icons.Refresh(context.Background(), "proxy", nil); err != nil || len(asked) != 0 {
		t.Errorf("asked = %v, %v", asked, err)
	}
	if apps, err := icons.Uploaded(); err != nil || !slices.Equal(apps, []string{"Bridge", "proxy"}) {
		t.Errorf("uploaded = %v, %v", apps, err)
	}
	if read("Bridge") != "own" || read("proxy") != "own" {
		t.Error("uploaded icon not read")
	}

	if err := icons.Remove("proxy"); err != nil {
		t.Fatal(err)
	}
	if err := icons.Fetch(context.Background(), "proxy", nil); err != nil || read("proxy") != "downloaded" {
		t.Errorf("after removal = %q, %v", read("proxy"), err)
	}
	if err := icons.Upload("../escape", []byte("own")); !errors.Is(err, ErrName) {
		t.Errorf("escape: %v", err)
	}
}
