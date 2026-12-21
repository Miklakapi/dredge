package store

import (
	"encoding/json"
	"time"

	"github.com/Miklakapi/dredge/internal/probe"
)

// ServerUpdates are the packages of a server that have a newer version.
type ServerUpdates struct {
	Server   string
	Probe    string          // The version of the probe that answered. Empty when none ever did.
	Problem  string          // Why they are unknown. Empty when the server answered.
	Packages []probe.Upgrade // What the last answer said, kept when the server does not answer.
	Checked  time.Time       // The last time the server answered. Zero when it never did.
}

// Security is the number of packages with a security update.
func (u ServerUpdates) Security() int {
	count := 0
	for _, p := range u.Packages {
		if p.Security {
			count++
		}
	}

	return count
}

// SaveServerUpdates replaces what is known about all servers, so a server that is gone is forgotten.
func (s Store) SaveServerUpdates(all []ServerUpdates) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM server_updates`); err != nil {
		return err
	}

	for _, u := range all {
		packages, err := json.Marshal(append([]probe.Upgrade{}, u.Packages...))
		if err != nil {
			return err
		}

		var checked int64
		if !u.Checked.IsZero() {
			checked = u.Checked.Unix()
		}

		_, err = tx.Exec(`INSERT INTO server_updates VALUES (?, ?, ?, ?, ?)`,
			u.Server, u.Probe, u.Problem, packages, checked)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// AllServerUpdates are kept by the name of the server.
func (s Store) AllServerUpdates() (map[string]ServerUpdates, error) {
	rows, err := s.db.Query(`SELECT server, probe, problem, packages, checked FROM server_updates`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all := map[string]ServerUpdates{}
	for rows.Next() {
		var u ServerUpdates
		var packages string
		var checked int64
		if err := rows.Scan(&u.Server, &u.Probe, &u.Problem, &packages, &checked); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(packages), &u.Packages); err != nil {
			return nil, err
		}
		if checked != 0 {
			u.Checked = time.Unix(checked, 0)
		}
		all[u.Server] = u
	}

	return all, rows.Err()
}
