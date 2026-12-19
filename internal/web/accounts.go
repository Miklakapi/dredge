package web

import (
	"context"
	"errors"

	"github.com/Miklakapi/weblogin"

	"github.com/Miklakapi/dredge/internal/store"
)

// dredge has one account, without a username.
const owner = "owner"

// accounts tells weblogin about the account of dredge.
type accounts struct{ store store.Store }

func (a accounts) Check(_ context.Context, _, password string) (string, bool, error) {
	hash, err := a.store.PasswordHash()

	return owner, weblogin.CheckPassword(hash, password), err
}

// Stamp is the hash of the password, so resetting it ends the sessions.
func (a accounts) Stamp(context.Context, string) ([]byte, error) {
	return a.store.PasswordHash()
}

// Ready is false while there is no password.
func (a accounts) Ready(context.Context) (bool, error) {
	hash, err := a.store.PasswordHash()

	return len(hash) > 0, err
}

func (a accounts) SetUp(_ context.Context, passwordHash []byte) (string, error) {
	err := a.store.SetUpPassword(passwordHash)
	if errors.Is(err, store.ErrPasswordSet) {
		err = weblogin.ErrPasswordSet
	}

	return owner, err
}
