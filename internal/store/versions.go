package store

import (
	"time"

	"github.com/Miklakapi/dredge/internal/tags"
)

// Versions are the newer versions of an image that its registry offers.
type Versions struct {
	Image string
	tags.Newer
	Problem string    // Why they are unknown. Empty when the registry was asked.
	Checked time.Time // The last time the registry answered.
}

// SaveVersions replaces what is known about all images, so an image that is gone is forgotten.
func (s Store) SaveVersions(versions []Versions) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM versions`); err != nil {
		return err
	}

	for _, v := range versions {
		_, err := tx.Exec(`INSERT INTO versions VALUES (?, ?, ?, ?, ?, ?)`,
			v.Image, v.Patch, v.Minor, v.Major, v.Problem, v.Checked.Unix())
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// AllVersions are kept by the name of the image.
func (s Store) AllVersions() (map[string]Versions, error) {
	rows, err := s.db.Query(`SELECT image, patch, minor, major, problem, checked FROM versions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all := map[string]Versions{}
	for rows.Next() {
		var v Versions
		var checked int64
		if err := rows.Scan(&v.Image, &v.Patch, &v.Minor, &v.Major, &v.Problem, &checked); err != nil {
			return nil, err
		}
		v.Checked = time.Unix(checked, 0)
		all[v.Image] = v
	}

	return all, rows.Err()
}
