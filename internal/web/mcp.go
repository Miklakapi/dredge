package web

import (
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"

	"github.com/Miklakapi/weblogin"
)

// bearer lets in who sends the token. Wrong ones are blocked like wrong passwords,
// but counted apart from them.
func bearer(token string, guard *weblogin.Guard, proxies []netip.Prefix, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		given, sent := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !sent {
			http.Error(w, "token required", http.StatusUnauthorized)
			return
		}

		address := weblogin.ClientAddress(r, proxies)

		ok, blocked, err := guard.Try(address, func() (bool, error) { return matches(given, token), nil })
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

func matches(given, expected string) bool {
	a, b := sha256.Sum256([]byte(given)), sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}
