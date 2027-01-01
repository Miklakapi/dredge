// Package web serves the page with the findings.
package web

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/Miklakapi/weblogin"

	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/mcptools"
	"github.com/Miklakapi/dredge/internal/store"
)

//go:embed static
var static embed.FS

// Scans starts the scans for CVEs and the looks for newer versions, and tells whether they are going.
type Scans interface {
	RunVulnerabilities()
	RunUpdates()
	RunServer(name string)
	RunRepository(name string)
	RunRepositoryUpdates(name string)
	RunServerUpdates(name string)
	Scanning() bool
	Checking() bool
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
// The files of the page are public, the data needs a login, or a token over MCP.
func New(cfg config.WebConfig, db store.Store, urgent func(store.Record) bool, scans Scans, icons Icons) (http.Handler, error) {
	sessions, err := weblogin.NewSQLite(db.DB())
	if err != nil {
		return nil, err
	}
	proxies, err := weblogin.ParseProxies(cfg.Login.TrustedProxies)
	if err != nil {
		return nil, err
	}
	a := accounts{db}
	login, err := weblogin.NewWeb("dredge", weblogin.New(sessions, a, weblogin.Lifetimes{}), cfg.Login)
	if err != nil {
		return nil, err
	}

	s := server{store: db, urgent: urgent, scans: scans, icons: icons}

	// The directory is embedded, so it cannot be missing.
	files, _ := fs.Sub(static, "static")

	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	login.Routes(mux)
	login.DeviceRoutes(mux)
	login.TOTPRoutes(mux)
	login.SetUpRoutes(mux, a)

	require := func(next http.HandlerFunc) http.HandlerFunc {
		return login.Require(func(w http.ResponseWriter, r *http.Request, _ weblogin.Session) { next(w, r) })
	}
	mux.HandleFunc("GET /api/findings", require(s.findings))
	mux.HandleFunc("GET /api/export.csv", require(s.export))
	mux.HandleFunc("GET /api/icons", require(s.uploadedIcons))
	mux.HandleFunc("GET /api/icons/{app}", require(s.icon))
	mux.HandleFunc("PUT /api/icons/{app}", require(s.uploadIcon))
	mux.HandleFunc("DELETE /api/icons/{app}", require(s.removeIcon))
	mux.HandleFunc("POST /api/icons/refresh", require(s.refreshIcons))
	mux.HandleFunc("GET /api/servers", require(s.servers))
	mux.HandleFunc("POST /api/servers", require(s.addServer))
	mux.HandleFunc("PUT /api/servers/{name}", require(s.moveServer))
	mux.HandleFunc("DELETE /api/servers/{name}", require(s.removeServer))
	mux.HandleFunc("POST /api/servers/{name}/scan", require(s.scanServer))
	mux.HandleFunc("POST /api/servers/{name}/check-updates", require(s.checkServerUpdates))
	mux.HandleFunc("GET /api/repositories", require(s.repositories))
	mux.HandleFunc("POST /api/repositories", require(s.addRepository))
	mux.HandleFunc("DELETE /api/repositories/{name}", require(s.removeRepository))
	mux.HandleFunc("POST /api/repositories/{name}/scan", require(s.scanRepository))
	mux.HandleFunc("POST /api/repositories/{name}/check-updates", require(s.checkRepositoryUpdates))
	mux.HandleFunc("GET /api/git-tokens", require(s.gitTokens))
	mux.HandleFunc("POST /api/git-tokens", require(s.setGitToken))
	mux.HandleFunc("DELETE /api/git-tokens/{address}", require(s.removeGitToken))
	mux.HandleFunc("POST /api/scan", require(s.scan))
	mux.HandleFunc("POST /api/check-updates", require(s.checkUpdates))
	mux.HandleFunc("POST /api/read", require(s.read))
	mux.HandleFunc("POST /api/ignore", require(s.ignore))
	mux.HandleFunc("POST /api/restore", require(s.restore))

	mux.HandleFunc("GET /api/mcp-tokens", require(s.mcpTokens))
	mux.HandleFunc("POST /api/mcp-tokens", require(s.addMCPToken))
	mux.HandleFunc("DELETE /api/mcp-tokens/{id}", require(s.removeMCPToken))

	guard := weblogin.NewGuard(cfg.Login.LoginAttempts, cfg.Login.BlockFor)
	tools := bearer(db, guard, proxies, http.MaxBytesHandler(mcptools.New(db, urgent), 1<<16))
	mux.Handle("POST /mcp", tools)
	mux.Handle("GET /mcp", tools)

	// Other pages cannot make the browser post here.
	return secure(http.NewCrossOriginProtection().Handler(mux)), nil
}

func fail(w http.ResponseWriter, message string, err error) {
	slog.Error(message, "error", err)
	http.Error(w, message, http.StatusInternalServerError)
}

// The page loads nothing from elsewhere, the QR code comes within the answer, and
// it is not meant to be framed.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
