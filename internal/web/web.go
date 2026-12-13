// Package web serves the page with the findings.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"sync"

	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/store"
)

//go:embed static
var static embed.FS

type server struct {
	store  store.Store
	urgent func(store.Record) bool
}

// New needs urgent to mark the findings the same way the alert picks them.
// The files of the page are public, the data needs a login.
func New(cfg config.WebConfig, db store.Store, urgent func(store.Record) bool) (http.Handler, error) {
	tokens, err := newTokens(cfg, db)
	if err != nil {
		return nil, err
	}

	s := server{store: db, urgent: urgent}
	l := login{cfg: cfg, tokens: tokens, delay: &sync.Mutex{}}

	// The directory is embedded, so it cannot be missing.
	files, _ := fs.Sub(static, "static")

	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("POST /api/login", l.logIn)
	mux.HandleFunc("POST /api/refresh", l.refresh)
	mux.HandleFunc("POST /api/logout", l.logOut)
	mux.HandleFunc("GET /api/findings", l.require(s.findings))

	// Other pages cannot make the browser post here.
	return secure(http.NewCrossOriginProtection().Handler(mux)), nil
}

// The page loads nothing from elsewhere and is not meant to be framed.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
