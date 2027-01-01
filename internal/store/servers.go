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
	// It did not answer the last time, so its findings are older.
	Unreachable bool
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
	rows, err := s.db.Query(`SELECT name, address, host_key, unreachable FROM servers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var servers []Server
	for rows.Next() {
		var server Server
		if err := rows.Scan(&server.Name, &server.Address, &server.HostKey, &server.Unreachable); err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}

	return servers, rows.Err()
}

// AddServer fails when there is one of this name.
func (s Store) AddServer(name, address string) error {
	_, err := s.db.Exec(`INSERT INTO servers VALUES (?, ?, '', 0)`, name, address)
	return err
}

// MoveServer changes the address. Another machine may answer there, so its key is learned
// again and the list of packages of the old one is dropped.
func (s Store) MoveServer(name, address string) error {
	return s.inTransaction(func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE servers SET address = ?, host_key = '', unreachable = 0 WHERE name = ?`, address, name)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`DELETE FROM server_lists WHERE server = ?`, name)
		return err
	})
}

func (s Store) TrustHostKey(name, hostKey string) error {
	_, err := s.db.Exec(`UPDATE servers SET host_key = ? WHERE name = ?`, hostKey, name)
	return err
}

func (s Store) MarkUnreachable(name string, unreachable bool) error {
	_, err := s.db.Exec(`UPDATE servers SET unreachable = ? WHERE name = ?`, unreachable, name)
	return err
}

// RemoveServer also forgets everything found on it.
func (s Store) RemoveServer(name string) error {
	app := Server{Name: name}.App()

	return s.inTransaction(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM servers WHERE name = ?`, name); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM server_lists WHERE server = ?`, name); err != nil {
			return err
		}
		return removeApp(tx, app)
	})
}

// removeApp drops what was found on a server or in a repository.
func removeApp(tx *sql.Tx, app string) error {
	for _, table := range []string{"findings", "images", "ignores"} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE app = ?`, app); err != nil {
			return err
		}
	}

	return nil
}
