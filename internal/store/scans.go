package store

import (
	"database/sql"
	"errors"
	"time"
)

// Scan is the summary of a finished run.
type Scan struct {
	AppsChecked time.Time // Apps with no image seen since then run no more.
	Finished    time.Time // With the servers.
	Images      int
	Failed      int // Images that were not scanned.
}

func (s Store) RecordScan(scan Scan) error {
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO last_scan (id, apps_checked, finished, images, failed)
		VALUES (1, ?, ?, ?, ?)`, scan.AppsChecked.Unix(), scan.Finished.Unix(), scan.Images, scan.Failed)
	return err
}

// LastScan is zero when there was none.
func (s Store) LastScan() (Scan, error) {
	var scan Scan
	var appsChecked, finished int64

	err := s.db.QueryRow(`SELECT apps_checked, finished, images, failed FROM last_scan`).
		Scan(&appsChecked, &finished, &scan.Images, &scan.Failed)
	if errors.Is(err, sql.ErrNoRows) {
		return Scan{}, nil
	}
	if err != nil {
		return Scan{}, err
	}

	scan.AppsChecked, scan.Finished = time.Unix(appsChecked, 0), time.Unix(finished, 0)
	return scan, nil
}
