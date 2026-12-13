package store

import (
	"database/sql"
	"errors"
	"time"
)

// Scan is the summary of a finished run.
type Scan struct {
	Finished time.Time
	Images   int
	Failed   int // Images that were not scanned.
}

func (s Store) RecordScan(scan Scan) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO last_scan VALUES (1, ?, ?, ?)`, scan.Finished.Unix(), scan.Images, scan.Failed)
	return err
}

// LastScan is zero when there was none.
func (s Store) LastScan() (Scan, error) {
	var scan Scan
	var finished int64

	err := s.db.QueryRow(`SELECT finished, images, failed FROM last_scan`).Scan(&finished, &scan.Images, &scan.Failed)
	if errors.Is(err, sql.ErrNoRows) {
		return Scan{}, nil
	}
	if err != nil {
		return Scan{}, err
	}

	scan.Finished = time.Unix(finished, 0)
	return scan, nil
}
