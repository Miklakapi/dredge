package web

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/Miklakapi/dredge/internal/icons"
	"github.com/Miklakapi/dredge/internal/store"
)

const maxIconSize = 1 << 20

// refreshIcons downloads the pictures of all apps again, without a scan.
func (s server) refreshIcons(w http.ResponseWriter, r *http.Request) {
	apps, err := s.appImages()
	if err != nil {
		fail(w, "icons not refreshed", err)
		return
	}

	for app, images := range apps {
		// The next app would most likely fail the same way.
		if err := s.icons.Refresh(r.Context(), app, images); err != nil {
			slog.Warn("icons not downloaded", "app", app, "error", err)
			http.Error(w, "the icons cannot be downloaded now", http.StatusBadGateway)
			return
		}
	}

	w.WriteHeader(http.StatusNoContent)
}

// appImages returns the names of the images of every app. Servers and repositories have no pictures.
func (s server) appImages() (map[string][]string, error) {
	images, err := s.store.Images()
	if err != nil {
		return nil, err
	}

	apps := map[string][]string{}
	for _, image := range images {
		if !store.IsServer(image.App) && !store.IsRepository(image.App) {
			apps[image.App] = append(apps[image.App], image.Name)
		}
	}

	return apps, nil
}

func (s server) uploadedIcons(w http.ResponseWriter, _ *http.Request) {
	apps, err := s.icons.Uploaded()
	if err != nil {
		fail(w, "cannot read the icons", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// It fails only when the browser is gone.
	_ = json.NewEncoder(w).Encode(apps)
}

func (s server) uploadIcon(w http.ResponseWriter, r *http.Request) {
	app := r.PathValue("app")
	if app == "dredge" {
		http.Error(w, "dredge has its own logo", http.StatusBadRequest)
		return
	}

	icon, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxIconSize))
	if err != nil {
		http.Error(w, "an icon is a file of at most 1 MiB", http.StatusRequestEntityTooLarge)
		return
	}
	if !isPNG(icon) && !isSVG(icon) {
		http.Error(w, "an icon is an SVG or a PNG", http.StatusUnsupportedMediaType)
		return
	}

	err = s.icons.Upload(app, icon)
	if errors.Is(err, icons.ErrName) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		fail(w, "icon not added", err)
		return
	}
	slog.Info("icon added", "app", app)

	w.WriteHeader(http.StatusNoContent)
}

func (s server) removeIcon(w http.ResponseWriter, r *http.Request) {
	app := r.PathValue("app")
	err := s.icons.Remove(app)
	if errors.Is(err, icons.ErrName) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		fail(w, "icon not removed", err)
		return
	}
	slog.Info("icon removed", "app", app)

	s.fetchIcon(r.Context(), app)

	w.WriteHeader(http.StatusNoContent)
}

// The app may have had a picture of the user since before its first scan, so there is
// none to go back to yet.
func (s server) fetchIcon(ctx context.Context, app string) {
	apps, err := s.appImages()
	if images, known := apps[app]; known {
		err = s.icons.Fetch(ctx, app, images)
	}
	if err != nil {
		slog.Warn("icons not downloaded", "app", app, "error", err)
	}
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

	contentType := "image/svg+xml"
	if isPNG(icon) {
		contentType = "image/png"
	}

	// The file comes from elsewhere: it may style itself, but do nothing more.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Write(icon)
}

func isPNG(picture []byte) bool {
	return http.DetectContentType(picture) == "image/png"
}

// An SVG is XML, and its first element says so.
func isSVG(picture []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(picture))
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		if element, ok := token.(xml.StartElement); ok {
			return element.Name.Local == "svg"
		}
	}
}
