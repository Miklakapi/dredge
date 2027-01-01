package store

import (
	"database/sql"
	"fmt"
)

// Changes of schema.sql, oldest first. A database remembers how many it has had,
// so only add to the end.
var migrations = []string{
	// The time the apps were checked is not the end of the scan, which the servers make later.
	`ALTER TABLE last_scan RENAME COLUMN finished TO apps_checked;
	 ALTER TABLE last_scan ADD COLUMN finished INTEGER NOT NULL DEFAULT 0;
	 UPDATE last_scan SET finished = apps_checked;`,

	// The only account. The first visit sets its password, empty means there is none yet.
	`CREATE TABLE account (
	     id            INTEGER PRIMARY KEY CHECK (id = 1),
	     password_hash BLOB    NOT NULL
	 );
	 INSERT INTO account VALUES (1, x'');`,

	// weblogin keeps the logins in its own table. New databases never had these.
	`DROP TABLE IF EXISTS tokens;
	 DROP TABLE IF EXISTS secret;`,

	// Tokens of assistants that read over MCP. Only their hashes are kept.
	`CREATE TABLE mcp_tokens (
	     id   INTEGER PRIMARY KEY AUTOINCREMENT,
	     name TEXT    NOT NULL,
	     hash BLOB    NOT NULL UNIQUE
	 );`,

	// The newer versions of every running image, as its registry knows them.
	`CREATE TABLE versions (
	     image   TEXT    PRIMARY KEY,
	     patch   TEXT    NOT NULL,
	     minor   TEXT    NOT NULL,
	     major   TEXT    NOT NULL,
	     problem TEXT    NOT NULL,
	     floating INTEGER NOT NULL,
	     source  TEXT    NOT NULL,
	     version TEXT    NOT NULL,
	     checked INTEGER NOT NULL
	 );`,

	// The packages of every server that have a newer version, as JSON.
	`CREATE TABLE server_updates (
	     server   TEXT    PRIMARY KEY,
	     probe    TEXT    NOT NULL,
	     problem  TEXT    NOT NULL,
	     packages TEXT    NOT NULL,
	     checked  INTEGER NOT NULL
	 );`,

	// Repositories whose dependencies are checked, and the tokens which read the private ones.
	`CREATE TABLE repositories (
	     name TEXT PRIMARY KEY,
	     url  TEXT NOT NULL
	 );
	 CREATE TABLE git_tokens (
	     address TEXT PRIMARY KEY,
	     token   TEXT NOT NULL
	 );`,

	// What of a repository the last scan could not check.
	`ALTER TABLE images ADD COLUMN unchecked TEXT NOT NULL DEFAULT '';`,

	// The direct dependencies of every repository that have a newer version, as JSON.
	`CREATE TABLE repository_updates (
	     repository TEXT    PRIMARY KEY,
	     problem    TEXT    NOT NULL,
	     packages   TEXT    NOT NULL,
	     checked    INTEGER NOT NULL
	 );`,
}

// migrate makes all the missing changes, or none.
func (s Store) migrate() error {
	return s.inTransaction(func(tx *sql.Tx) error {
		var done int
		if err := tx.QueryRow(`PRAGMA user_version`).Scan(&done); err != nil {
			return err
		}
		if done >= len(migrations) {
			return nil
		}

		for i, change := range migrations[done:] {
			if _, err := tx.Exec(change); err != nil {
				return fmt.Errorf("migration %d: %w", done+i+1, err)
			}
		}

		// A pragma takes no parameters.
		_, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, len(migrations)))
		return err
	})
}
