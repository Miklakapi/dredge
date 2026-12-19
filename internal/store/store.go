// Package store remembers what the scans found and what the user ignores.
package store

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Miklakapi/dredge/internal/scanner"
)

//go:embed schema.sql
var schema string

type Found struct {
	scanner.Finding
	Image string
}

type Record struct {
	App string
	Found
	FirstSeen time.Time
	Alerted   bool
	Seen      bool
	Ignored   *Ignore // Nil when it is not ignored now.
}

type Store struct {
	db *sql.DB
}

func Open(path string) (Store, error) {
	if err := makePrivate(path); err != nil {
		return Store{}, fmt.Errorf("database: %w", err)
	}

	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return Store{}, fmt.Errorf("database: %w", err)
	}

	// SQLite has one writer, one connection saves us from "database is locked".
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return Store{}, fmt.Errorf("database %s: %w", path, err)
	}

	store := Store{db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return Store{}, fmt.Errorf("database %s: %w", path, err)
	}

	return store, nil
}

// The database holds the password hash and the SSH key, so only its owner may read
// it. SQLite gives the files it adds next to it the same permissions.
func makePrivate(path string) error {
	file, err := os.OpenFile(path, os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()

	// Also for a database made before it was private.
	return file.Chmod(0o600)
}

// inTransaction saves everything the change did, or nothing.
func (s Store) inTransaction(change func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := change(tx); err != nil {
		return err
	}

	return tx.Commit()
}

// DB is where weblogin keeps the sessions.
func (s Store) DB() *sql.DB {
	return s.db
}

func (s Store) Close() error {
	return s.db.Close()
}
