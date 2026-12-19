package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/Miklakapi/weblogin"

	"github.com/Miklakapi/dredge/internal/store"
)

func (s server) mcpTokens(w http.ResponseWriter, _ *http.Request) {
	tokens, err := s.store.MCPTokens()
	if err != nil {
		fail(w, "cannot read the tokens", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	// It fails only when the browser is gone.
	_ = json.NewEncoder(w).Encode(tokens)
}

// addMCPToken answers with the new token, the only time it can be seen.
func (s server) addMCPToken(w http.ResponseWriter, r *http.Request) {
	var request struct{ Name string }
	if !decode(w, r, &request) {
		return
	}
	name := strings.TrimSpace(request.Name)
	if name == "" {
		http.Error(w, "a name is required", http.StatusBadRequest)
		return
	}

	token := rand.Text()
	if err := s.store.AddMCPToken(name, hashToken(token)); err != nil {
		fail(w, "token not added", err)
		return
	}
	slog.Info("MCP token added", "name", name)

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
}

func (s server) removeMCPToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	if err := s.store.RemoveMCPToken(id); err != nil {
		fail(w, "token not removed", err)
		return
	}
	slog.Info("MCP token removed", "id", id)

	w.WriteHeader(http.StatusNoContent)
}

// The token is random and long, so a fast hash is enough.
func hashToken(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

// bearer lets in who sends one of the tokens. Wrong ones are blocked like wrong
// passwords, but counted apart from them.
func bearer(db store.Store, guard *weblogin.Guard, proxies []netip.Prefix, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		given, sent := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !sent {
			http.Error(w, "token required", http.StatusUnauthorized)
			return
		}

		address := weblogin.ClientAddress(r, proxies)

		ok, blocked, err := guard.Try(address, func() (bool, error) { return db.MCPTokenKnown(hashToken(given)) })
		switch {
		case err != nil:
			fail(w, "token not checked", err)
		case blocked > 0:
			http.Error(w, "too many wrong tokens", http.StatusTooManyRequests)
		case !ok:
			slog.Info("wrong MCP token", "address", address)
			http.Error(w, "wrong token", http.StatusUnauthorized)
		default:
			next.ServeHTTP(w, r)
		}
	})
}
