package web

import (
	"errors"
	"io/fs"
	"net/http"
)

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
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Write(icon)
}
