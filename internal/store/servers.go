package store

import (
	"database/sql"
	"strings"
)

// Findings of a server are kept like those of an app. No app has a colon in its name.
const serverPrefix = "server:"

// Server is a machine that is scanned over SSH. The name identifies it, so it does not change.
type Server struct {
	Name    string
	Address string
	HostKey string // Empty until the first connection.
}

// IsServer tells the name of a server from the one of an app.
func IsServer(app string) bool {
	return strings.HasPrefix(app, serverPrefix)
}

// App is the name that the findings and images of the server are saved under.
func (s Server) App() string {
	return serverPrefix + s.Name
}

// Servers sorted by name.
func (s Store) Servers() ([]Server, error) {
	rows, err := s.db.Query(`SELECT name, address, host_key FROM servers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var servers []Server
	for rows.Next() {
		var server Server
		if err := rows.Scan(&server.Name, &server.Address, &server.HostKey); err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}

	return servers, rows.Err()
}

// AddServer fails when there is one of this name.
func (s Store) AddServer(name, address string) error {
	_, err := s.db.Exec(`INSERT INTO servers VALUES (?, ?, '')`, name, address)
	return err
}

// MoveServer changes the address. Another machine may answer there, so its key is learned again.
func (s Store) MoveServer(name, address string) error {
	_, err := s.db.Exec(`UPDATE servers SET address = ?, host_key = '' WHERE name = ?`, address, name)
	return err
}

func (s Store) TrustHostKey(name, hostKey string) error {
	_, err := s.db.Exec(`UPDATE servers SET host_key = ? WHERE name = ?`, hostKey, name)
	return err
}

// RemoveServer also forgets everything found on it.
func (s Store) RemoveServer(name string) error {
	app := Server{Name: name}.App()

	return s.inTransaction(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM servers WHERE name = ?`, name); err != nil {
			return err
		}
		for _, table := range []string{"findings", "images", "ignores"} {
			if _, err := tx.Exec(`DELETE FROM `+table+` WHERE app = ?`, app); err != nil {
				return err
			}
		}
		return nil
	})
}
