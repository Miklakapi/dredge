package store

import "time"

// AddToken lets a refresh token be used until it ends. Ended ones are removed
// on the way, so the table does not grow without end.
func (s Store) AddToken(id string, expires, now time.Time) error {
	if _, err := s.db.Exec(`DELETE FROM tokens WHERE expires <= ?`, now.Unix()); err != nil {
		return err
	}

	_, err := s.db.Exec(`INSERT INTO tokens VALUES (?, ?)`, id, expires.Unix())
	return err
}

// TakeToken removes the token and tells whether it was there, so it works only once.
func (s Store) TakeToken(id string) (bool, error) {
	result, err := s.db.Exec(`DELETE FROM tokens WHERE id = ?`, id)
	if err != nil {
		return false, err
	}

	removed, err := result.RowsAffected()
	return removed == 1, err
}
