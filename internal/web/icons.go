package web

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/Miklakapi/dredge/internal/store"
)

// refreshIcons downloads the pictures of all apps again, without a scan.
func (s server) refreshIcons(w http.ResponseWriter, r *http.Request) {
	images, err := s.store.Images()
	if err != nil {
		fail(w, "icons not refreshed", err)
		return
	}

	names := map[string][]string{}
	for _, image := range images {
		if !store.IsServer(image.App) {
			names[image.App] = append(names[image.App], image.Name)
		}
	}

	for app, images := range names {
		// The next app would most likely fail the same way.
		if err := s.icons.Refresh(r.Context(), app, images); err != nil {
			slog.Warn("icons not downloaded", "app", app, "error", err)
			http.Error(w, "the icons cannot be downloaded now", http.StatusBadGateway)
			return
		}
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s server) icon(w http.ResponseWriter, r *http.Request) {
	icon, err := s.icons.Read(r.PathValue("app"))
	if errors.Is(err, fs.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, "icon not read", err)
		return
	}

	// The file comes from elsewhere: it may style itself, but do nothing more.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Write(icon)
}
