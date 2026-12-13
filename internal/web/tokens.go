package web

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/store"
)

type tokenKind struct {
	cookie string // Also the audience of the token, so one kind cannot pose as the other.
	path   string // Where the browser sends it.
	lasts  time.Duration
}

var (
	accessToken  = tokenKind{cookie: "dredge_access", path: "/", lasts: 15 * time.Minute}
	refreshToken = tokenKind{cookie: "dredge_refresh", path: "/api", lasts: 30 * 24 * time.Hour}
)

type tokens struct {
	key   []byte
	store store.Store
}

// The key covers the username and password, so changing them ends every token.
func newTokens(cfg config.WebConfig, db store.Store) (tokens, error) {
	secret, err := db.Secret()
	if err != nil {
		return tokens{}, err
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(cfg.Username + "\x00" + cfg.Password))

	return tokens{key: mac.Sum(nil), store: db}, nil
}

// issue returns a signed token and its ID.
func (t tokens) issue(kind tokenKind, now time.Time) (string, string, error) {
	id := rand.Text()

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		ID:        id,
		Audience:  jwt.ClaimStrings{kind.cookie},
		ExpiresAt: jwt.NewNumericDate(now.Add(kind.lasts)),
	}).SignedString(t.key)

	return signed, id, err
}

// read returns the ID of the token of this kind, when the request has a valid one.
func (t tokens) read(r *http.Request, kind tokenKind) (string, bool) {
	c, err := r.Cookie(kind.cookie)
	if err != nil {
		return "", false
	}

	var claims jwt.RegisteredClaims
	_, err = jwt.ParseWithClaims(c.Value, &claims, func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithAudience(kind.cookie),
		jwt.WithExpirationRequired())

	return claims.ID, err == nil
}
