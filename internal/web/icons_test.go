package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

type refreshedIcons struct {
	apps []string
	err  error
}

func (r *refreshedIcons) Read(string) ([]byte, error) { return nil, nil }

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

	icons := &refreshedIcons{}
	refresh := func() int {
		response := httptest.NewRecorder()
		server{store: db, icons: icons}.refreshIcons(response, httptest.NewRequest(http.MethodPost, "/", nil))
		return response.Code
	}

	if code := refresh(); code != http.StatusNoContent || !slices.Equal(icons.apps, []string{"loki"}) {
		t.Errorf("code = %d, refreshed %v", code, icons.apps)
	}
	icons.err = errors.New("offline")
	if code := refresh(); code != http.StatusBadGateway {
		t.Errorf("code without the collection = %d", code)
	}
}
