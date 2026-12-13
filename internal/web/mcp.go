package web

import (
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// bearer lets in who sends the token. Wrong ones count like wrong passwords, though
// apart from them, so a working assistant does not forgive mistakes on the login page.
func bearer(token string, guard *guard, proxies []netip.Prefix, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		given, sent := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !sent {
			http.Error(w, "token required", http.StatusUnauthorized)
			return
		}

		address := clientAddress(r, proxies)

		ok, blocked := guard.try(address, time.Now(), func() bool { return matches(given, token) })
		switch {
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
