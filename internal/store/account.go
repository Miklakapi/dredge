package store

import "errors"

var ErrPasswordSet = errors.New("the password is already set")

// PasswordHash is empty while there is no password.
func (s Store) PasswordHash() ([]byte, error) {
	var hash []byte
	err := s.db.QueryRow(`SELECT password_hash FROM account`).Scan(&hash)

	return hash, err
}

// SetUpPassword works only while there is no password.
func (s Store) SetUpPassword(hash []byte) error {
	result, err := s.db.Exec(`UPDATE account SET password_hash = ? WHERE length(password_hash) = 0`, hash)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err == nil && changed == 0 {
		return ErrPasswordSet
	}

	return err
}

// ResetPassword lets the next visit set the password again.
func (s Store) ResetPassword() error {
	_, err := s.db.Exec(`UPDATE account SET password_hash = x''`)
	return err
}
