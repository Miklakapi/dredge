package store

import "time"

// Ignore hides a CVE of one app.
type Ignore struct {
	Reason   string
	Until    time.Time // Zero means no end date.
	UntilFix bool      // Ends when a fix appears.
}

// Ignore also makes the CVE alert again once the ignore ends.
func (s Store) Ignore(app, cve string, ignore Ignore) error {
	var until int64
	if !ignore.Until.IsZero() {
		until = ignore.Until.Unix()
	}

	_, err := s.db.Exec(`INSERT OR REPLACE INTO ignores VALUES (?, ?, ?, ?, ?)`,
		app, cve, ignore.Reason, until, ignore.UntilFix)
	if err != nil {
		return err
	}

	_, err = s.db.Exec(`UPDATE findings SET alerted = 0 WHERE app = ? AND cve = ?`, app, cve)
	return err
}

func (s Store) Unignore(app, cve string) error {
	_, err := s.db.Exec(`DELETE FROM ignores WHERE app = ? AND cve = ?`, app, cve)
	return err
}
