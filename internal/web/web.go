// Package web serves the page with the findings.
package web

import (
	"context"
	"embed"
	"io/fs"
	"net/http"

	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/mcptools"
	"github.com/Miklakapi/dredge/internal/store"
)

//go:embed static
var static embed.FS

// Scans starts scans and tells whether one is going.
type Scans interface {
	RunNow()
	RunServer(name string)
	Running() bool
}

// Icons keeps the pictures of the apps.
type Icons interface {
	// Read returns the SVG or PNG of an app, or fs.ErrNotExist.
	Read(app string) ([]byte, error)
	Fetch(ctx context.Context, app string, images []string) error
	Refresh(ctx context.Context, app string, images []string) error
	Upload(app string, icon []byte) error
	Remove(app string) error
	Uploaded() ([]string, error)
}

type server struct {
	store  store.Store
	urgent func(store.Record) bool
	scans  Scans
	icons  Icons
}

// New needs urgent to mark the findings the same way the alert picks them.
// The files of the page are public, the data needs a login, or the token over MCP.
func New(cfg config.WebConfig, db store.Store, urgent func(store.Record) bool, scans Scans, icons Icons) (http.Handler, error) {
	tokens, err := newTokens(cfg, db)
	if err != nil {
		return nil, err
	}

	s := server{store: db, urgent: urgent, scans: scans, icons: icons}
	proxies, err := cfg.Proxies()
	if err != nil {
		return nil, err
	}
	l := login{cfg: cfg, tokens: tokens, guard: newGuard(cfg), proxies: proxies}

	// The directory is embedded, so it cannot be missing.
	files, _ := fs.Sub(static, "static")

	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("POST /api/login", l.logIn)
	mux.HandleFunc("POST /api/refresh", l.refresh)
	mux.HandleFunc("POST /api/logout", l.logOut)
	mux.HandleFunc("GET /api/findings", l.require(s.findings))
	mux.HandleFunc("GET /api/icons", l.require(s.uploadedIcons))
	mux.HandleFunc("GET /api/icons/{app}", l.require(s.icon))
	mux.HandleFunc("PUT /api/icons/{app}", l.require(s.uploadIcon))
	mux.HandleFunc("DELETE /api/icons/{app}", l.require(s.removeIcon))
	mux.HandleFunc("POST /api/icons/refresh", l.require(s.refreshIcons))
	mux.HandleFunc("GET /api/servers", l.require(s.servers))
	mux.HandleFunc("POST /api/servers", l.require(s.addServer))
	mux.HandleFunc("PUT /api/servers/{name}", l.require(s.moveServer))
	mux.HandleFunc("DELETE /api/servers/{name}", l.require(s.removeServer))
	mux.HandleFunc("POST /api/servers/{name}/scan", l.require(s.scanServer))
	mux.HandleFunc("POST /api/scan", l.require(s.scan))
	mux.HandleFunc("POST /api/read", l.require(s.read))
	mux.HandleFunc("POST /api/ignore", l.require(s.ignore))
	mux.HandleFunc("POST /api/restore", l.require(s.restore))

	// Without a token there is nothing to let an assistant in with.
	if cfg.MCPToken != "" {
		tools := bearer(cfg.MCPToken, newGuard(cfg), proxies, http.MaxBytesHandler(mcptools.New(db, urgent), 1<<16))
		mux.Handle("POST /mcp", tools)
		mux.Handle("GET /mcp", tools)
	}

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
