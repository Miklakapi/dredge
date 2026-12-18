package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// oldDatabase has the first schema and a finished scan.
func oldDatabase(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dredge.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(schema + `INSERT INTO last_scan VALUES (1, 1000, 24, 1);`); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenMigratesAnOldDatabaseOnce(t *testing.T) {
	path := oldDatabase(t)
	want := Scan{AppsChecked: time.Unix(1000, 0), Finished: time.Unix(1000, 0), Images: 24, Failed: 1}

	for range 2 {
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if scan, err := db.LastScan(); err != nil || scan != want {
			t.Errorf("last scan = %+v, %v", scan, err)
		}
		db.Close()
	}
}

func TestFailedMigrationChangesNothing(t *testing.T) {
	path := oldDatabase(t)
	all := migrations
	t.Cleanup(func() { migrations = all })

	migrations = append(all[:len(all):len(all)], `ALTER TABLE nothing ADD COLUMN x`)
	if db, err := Open(path); err == nil {
		db.Close()
		t.Fatal("opened despite a broken migration")
	}

	// The first one was taken back as well, so it runs again.
	migrations = all
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
}
