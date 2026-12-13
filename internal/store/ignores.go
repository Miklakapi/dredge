package store

import (
	"database/sql"
	"time"
)

// Ignore hides a CVE of one app.
type Ignore struct {
	Reason   string
	Until    time.Time // Zero means no end date.
	UntilFix bool      // Ends when a fix appears.
}

// Vulnerability is a CVE of an app, in whatever packages.
type Vulnerability struct{ App, CVE string }

// Ignore also makes the CVEs alert again once the ignore ends.
func (s Store) Ignore(ignore Ignore, vulnerabilities ...Vulnerability) error {
	var until int64
	if !ignore.Until.IsZero() {
		until = ignore.Until.Unix()
	}

	return s.inTransaction(func(tx *sql.Tx) error {
		for _, v := range vulnerabilities {
			_, err := tx.Exec(`INSERT OR REPLACE INTO ignores VALUES (?, ?, ?, ?, ?)`,
				v.App, v.CVE, ignore.Reason, until, ignore.UntilFix)
			if err != nil {
				return err
			}

			if _, err := tx.Exec(`UPDATE findings SET alerted = 0 WHERE app = ? AND cve = ?`, v.App, v.CVE); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s Store) Unignore(vulnerabilities ...Vulnerability) error {
	return s.inTransaction(func(tx *sql.Tx) error {
		for _, v := range vulnerabilities {
			if _, err := tx.Exec(`DELETE FROM ignores WHERE app = ? AND cve = ?`, v.App, v.CVE); err != nil {
				return err
			}
		}
		return nil
	})
}
