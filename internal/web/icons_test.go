package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/icons"
	"github.com/Miklakapi/dredge/internal/store"
)

type refreshedIcons struct {
	Icons
	apps []string
	err  error
}

// Only what the test calls is there.
func (r *refreshedIcons) Fetch(context.Context, string, []string) error { return nil }

func (r *refreshedIcons) Refresh(_ context.Context, app string, _ []string) error {
	r.apps = append(r.apps, app)
	return r.err
}

func TestRefreshIcons(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "dredge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, app := range []string{"loki", "server:pi"} {
		if err := db.SaveImages(app, []store.Image{{Name: "image"}}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	refreshed := &refreshedIcons{}
	refresh := func() int {
		response := httptest.NewRecorder()
		server{store: db, icons: refreshed}.refreshIcons(response, httptest.NewRequest(http.MethodPost, "/", nil))
		return response.Code
	}

	if code := refresh(); code != http.StatusNoContent || !slices.Equal(refreshed.apps, []string{"loki"}) {
		t.Errorf("code = %d, refreshed %v", code, refreshed.apps)
	}
	refreshed.err = errors.New("offline")
	if code := refresh(); code != http.StatusBadGateway {
		t.Errorf("code without the collection = %d", code)
	}
}

func TestUploadIcon(t *testing.T) {
	s := server{icons: icons.New(t.TempDir())}
	upload := func(app, body string) int {
		request := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
		request.SetPathValue("app", app)
		response := httptest.NewRecorder()
		s.uploadIcon(response, request)
		return response.Code
	}

	for _, test := range []struct {
		app, body string
		code      int
	}{
		{"bridge", `<?xml version="1.0"?><svg/>`, http.StatusNoContent},
		{"bridge", "\x89PNG\r\n\x1a\n", http.StatusNoContent},
		{"bridge", "<html><svg/></html>", http.StatusUnsupportedMediaType},
		{"bridge", "<svg/>" + strings.Repeat(" ", maxIconSize), http.StatusRequestEntityTooLarge},
		{"..", "<svg/>", http.StatusBadRequest},
		{"dredge", "<svg/>", http.StatusBadRequest},
	} {
		if code := upload(test.app, test.body); code != test.code {
			t.Errorf("%s %.20q: code = %d, want %d", test.app, test.body, code, test.code)
		}
	}
}
