package web

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"time"

	"github.com/Miklakapi/dredge/internal/config"
)

const retryDelay = time.Second

type login struct {
	cfg     config.WebConfig
	tokens  tokens
	guard   *guard
	proxies []netip.Prefix
}

func (l login) logIn(w http.ResponseWriter, r *http.Request) {
	var given struct{ Username, Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&given); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	address := clientAddress(r, l.proxies)

	ok, blocked := l.guard.try(address, time.Now(), func() bool {
		// Both are always compared, so the time does not tell which one was wrong.
		userMatches := matches(given.Username, l.cfg.Username)
		passwordMatches := matches(given.Password, l.cfg.Password)
		return userMatches && passwordMatches
	})
	if blocked > 0 {
		http.Error(w, fmt.Sprintf("too many failed logins, try again in %.0f minutes", math.Ceil(blocked.Minutes())), http.StatusTooManyRequests)
		return
	}
	if !ok {
		slog.Info("failed login", "address", address)
		http.Error(w, "wrong username or password", http.StatusUnauthorized)
		return
	}

	l.start(w, r)
}

// refresh trades the refresh token for a new pair.
func (l login) refresh(w http.ResponseWriter, r *http.Request) {
	ok, err := l.takeRefreshToken(r)
	if err != nil {
		fail(w, "tokens not refreshed", err)
		return
	}
	if !ok {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}

	l.start(w, r)
}

func (l login) logOut(w http.ResponseWriter, r *http.Request) {
	if _, err := l.takeRefreshToken(r); err != nil {
		fail(w, "not logged out", err)
		return
	}

	http.SetCookie(w, cookie(r, accessToken, "", -1))
	http.SetCookie(w, cookie(r, refreshToken, "", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (l login) require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := l.tokens.read(r, accessToken); !ok {
			http.Error(w, "login required", http.StatusUnauthorized)
			return
		}

		next(w, r)
	}
}

// start gives the browser both tokens.
func (l login) start(w http.ResponseWriter, r *http.Request) {
	now := time.Now()

	access, _, err := l.tokens.issue(accessToken, now)
	if err != nil {
		fail(w, "not logged in", err)
		return
	}
	refresh, id, err := l.tokens.issue(refreshToken, now)
	if err != nil {
		fail(w, "not logged in", err)
		return
	}
	if err := l.tokens.store.AddToken(id, now.Add(refreshToken.lasts), now); err != nil {
		fail(w, "not logged in", err)
		return
	}

	http.SetCookie(w, cookie(r, accessToken, access, int(accessToken.lasts.Seconds())))
	http.SetCookie(w, cookie(r, refreshToken, refresh, int(refreshToken.lasts.Seconds())))
	w.WriteHeader(http.StatusNoContent)
}

// takeRefreshToken is true for a valid token that has not been used or logged out.
func (l login) takeRefreshToken(r *http.Request) (bool, error) {
	id, ok := l.tokens.read(r, refreshToken)
	if !ok {
		return false, nil
	}

	return l.tokens.store.TakeToken(id)
}

// The page also works over plain HTTP, when the proxy is down, so cookies are
// marked secure only when the browser came over HTTPS.
func cookie(r *http.Request, kind tokenKind, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     kind.cookie,
		Value:    value,
		Path:     kind.path,
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	}
}

func matches(given, expected string) bool {
	a, b := sha256.Sum256([]byte(given)), sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func fail(w http.ResponseWriter, message string, err error) {
	slog.Error(message, "error", err)
	http.Error(w, message, http.StatusInternalServerError)
}
