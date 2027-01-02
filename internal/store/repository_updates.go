package store

import (
	"encoding/json"
	"time"

	"github.com/Miklakapi/dredge/internal/tags"
)

// Upgrade is a direct dependency of a repository that has a newer version.
type Upgrade struct {
	Name    string `json:"name"`
	Current string `json:"current"`
	tags.Newer
}

// RepositoryUpdates are the dependencies of a repository that have a newer version.
type RepositoryUpdates struct {
	Repository string
	Problem    string    // What could not be looked up, empty when all was.
	Packages   []Upgrade // What was found the last time, kept when the repository is not reached.
	Checked    time.Time // The last time the repository was read. Zero when it never was.
}

// SaveRepositoryUpdates replaces what is known about all repositories, so a removed one is forgotten.
func (s Store) SaveRepositoryUpdates(all []RepositoryUpdates) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM repository_updates`); err != nil {
		return err
	}

	for _, u := range all {
		packages, err := json.Marshal(append([]Upgrade{}, u.Packages...))
		if err != nil {
			return err
		}

		var checked int64
		if !u.Checked.IsZero() {
			checked = u.Checked.Unix()
		}

		// One removed while the others were checked does not come back.
		_, err = tx.Exec(`INSERT INTO repository_updates SELECT ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM repositories WHERE name = ?)`,
			u.Repository, u.Problem, packages, checked, u.Repository)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// AllRepositoryUpdates are kept by the name of the repository.
func (s Store) AllRepositoryUpdates() (map[string]RepositoryUpdates, error) {
	rows, err := s.db.Query(`SELECT repository, problem, packages, checked FROM repository_updates`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all := map[string]RepositoryUpdates{}
	for rows.Next() {
		var u RepositoryUpdates
		var packages string
		var checked int64
		if err := rows.Scan(&u.Repository, &u.Problem, &packages, &checked); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(packages), &u.Packages); err != nil {
			return nil, err
		}
		if checked != 0 {
			u.Checked = time.Unix(checked, 0)
		}
		all[u.Repository] = u
	}

	return all, rows.Err()
}
