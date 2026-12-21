package store

import (
	"time"

	"github.com/Miklakapi/dredge/internal/tags"
)

// Versions are the newer versions of an image that its registry offers.
type Versions struct {
	Image string
	tags.Newer
	Problem  string    // Why they are unknown. Empty when the registry was asked.
	Floating bool      // The problem is a tag like latest, which should not be used.
	Source   string    // The address of the project, empty when the image does not say.
	Version  string    // What the image says its version is, empty when it does not say.
	Checked  time.Time // The last time the registry answered.
}

// HasUpdate tells whether a newer version was found.
func (v Versions) HasUpdate() bool {
	return v.Newer != (tags.Newer{})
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
		_, err := tx.Exec(`INSERT INTO versions VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			v.Image, v.Patch, v.Minor, v.Major, v.Problem, v.Floating, v.Source, v.Version, v.Checked.Unix())
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// AllVersions are kept by the name of the image.
func (s Store) AllVersions() (map[string]Versions, error) {
	rows, err := s.db.Query(`
		SELECT image, patch, minor, major, problem, floating, source, version, checked FROM versions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all := map[string]Versions{}
	for rows.Next() {
		var v Versions
		var checked int64
		if err := rows.Scan(&v.Image, &v.Patch, &v.Minor, &v.Major, &v.Problem, &v.Floating, &v.Source, &v.Version, &checked); err != nil {
			return nil, err
		}
		v.Checked = time.Unix(checked, 0)
		all[v.Image] = v
	}

	return all, rows.Err()
}
