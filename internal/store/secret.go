package store

import "crypto/rand"

// Secret is a random key created once, so logins survive restarts.
func (s Store) Secret() ([]byte, error) {
	fresh := make([]byte, 32)
	rand.Read(fresh) // It never fails.

	if _, err := s.db.Exec(`INSERT OR IGNORE INTO secret VALUES (1, ?)`, fresh); err != nil {
		return nil, err
	}

	var secret []byte
	err := s.db.QueryRow(`SELECT value FROM secret`).Scan(&secret)
	return secret, err
}
