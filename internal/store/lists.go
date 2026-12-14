package store

import (
	"database/sql"
	"errors"
)

// SaveList keeps the package list of a server, unless the server is gone.
func (s Store) SaveList(server string, list []byte) error {
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO server_lists
		SELECT ?1, ?2 WHERE EXISTS (SELECT 1 FROM servers WHERE name = ?1)`, server, list)
	return err
}

// List is nil when the server has not been scanned.
func (s Store) List(server string) ([]byte, error) {
	var list []byte
	err := s.db.QueryRow(`SELECT list FROM server_lists WHERE server = ?`, server).Scan(&list)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return list, err
}
