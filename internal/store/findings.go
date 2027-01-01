package store

import (
	"database/sql"
	"time"
)

type key struct{ cve, pkg string }

// Save replaces what is known about an app with the result of a successful scan of all
// its images, and returns how many findings are new. Ignores of CVEs that are gone
// are removed, so they do not pile up.
func (s Store) Save(app string, found []Found, now time.Time) (int, error) {
	return s.save(app, found, now, forgetAll)
}

// Add is Save for a scan that missed an image. Nothing known is removed, because it
// may be in that image.
func (s Store) Add(app string, found []Found, now time.Time) (int, error) {
	return s.save(app, found, now, forgetFound)
}

// forget removes the rows that the found ones take the place of.
type forget func(tx *sql.Tx, app string, found []Found, now time.Time) error

func forgetAll(tx *sql.Tx, app string, _ []Found, _ time.Time) error {
	_, err := tx.Exec(`DELETE FROM findings WHERE app = ?`, app)
	return err
}

// The rows that stay count as seen now, so they are not pruned while the app runs.
func forgetFound(tx *sql.Tx, app string, found []Found, now time.Time) error {
	if _, err := tx.Exec(`UPDATE findings SET last_seen = ? WHERE app = ?`, now.Unix(), app); err != nil {
		return err
	}

	for _, f := range found {
		if _, err := tx.Exec(`DELETE FROM findings WHERE app = ? AND cve = ? AND package = ?`, app, f.ID, f.Package); err != nil {
			return err
		}
	}

	return nil
}

func (s Store) save(app string, found []Found, now time.Time, forget forget) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	known, err := history(tx, app)
	if err != nil {
		return 0, err
	}

	if err := forget(tx, app, found, now); err != nil {
		return 0, err
	}

	added := 0
	for _, f := range merge(found) {
		past, ok := known[key{f.ID, f.Package}]
		if !ok {
			past.firstSeen = now.Unix()
			added++
		}

		_, err := tx.Exec(`INSERT INTO findings VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			app, f.ID, f.Package, f.Version, f.Image, f.Severity, f.FixedIn, f.Exploited, f.URL, past.firstSeen, now.Unix(), past.alerted, past.seen)
		if err != nil {
			return 0, err
		}
	}

	_, err = tx.Exec(`DELETE FROM ignores WHERE app = ?1 AND cve NOT IN (SELECT cve FROM findings WHERE app = ?1)`, app)
	if err != nil {
		return 0, err
	}

	return added, tx.Commit()
}

// past is what a new scan must not forget.
type past struct {
	firstSeen int64
	alerted   bool
	seen      bool
}

func history(tx *sql.Tx, app string) (map[key]past, error) {
	rows, err := tx.Query(`SELECT cve, package, first_seen, alerted, seen FROM findings WHERE app = ?`, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	known := map[key]past{}
	for rows.Next() {
		var id key
		var p past
		if err := rows.Scan(&id.cve, &id.pkg, &p.firstSeen, &p.alerted, &p.seen); err != nil {
			return nil, err
		}
		known[id] = p
	}

	return known, rows.Err()
}

// Findings returns everything, sorted by app and CVE.
func (s Store) Findings(now time.Time) ([]Record, error) {
	rows, err := s.db.Query(`
		SELECT f.app, f.cve, f.package, f.version, f.image, f.severity, f.fixed_in, f.exploited, f.url, f.first_seen, f.alerted, f.seen,
		       i.reason, i.until, i.until_fix
		FROM findings f
		LEFT JOIN ignores i ON i.app = f.app AND i.cve = f.cve
			AND (i.until = 0 OR i.until > ?)
			AND NOT (i.until_fix AND EXISTS (
				SELECT 1 FROM findings x WHERE x.app = f.app AND x.cve = f.cve AND x.fixed_in != ''))
		ORDER BY f.app, f.cve, f.package`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []Record
	for rows.Next() {
		var r Record
		var since int64
		var reason sql.NullString
		var until sql.NullInt64
		var untilFix sql.NullBool

		err := rows.Scan(&r.App, &r.ID, &r.Package, &r.Version, &r.Image, &r.Severity, &r.FixedIn, &r.Exploited, &r.URL,
			&since, &r.Alerted, &r.Seen, &reason, &until, &untilFix)
		if err != nil {
			return nil, err
		}

		r.FirstSeen = time.Unix(since, 0)
		if reason.Valid {
			r.Ignored = &Ignore{Reason: reason.String, UntilFix: untilFix.Bool}
			if until.Int64 != 0 {
				r.Ignored.Until = time.Unix(until.Int64, 0)
			}
		}

		records = append(records, r)
	}

	return records, rows.Err()
}

// Prune forgets apps that have not been scanned since the given time, e.g. removed ones.
// A shorter absence, like a stopped app, does not make its findings new again.
// A server or a repository stays, however long it is not reached, until it is removed.
// One removed during its scan goes here.
func (s Store) Prune(before time.Time) error {
	for _, table := range []string{"findings", "images"} {
		// Servers and repositories are gone only when removed from their lists.
		_, err := s.db.Exec(`DELETE FROM `+table+` WHERE CASE
			WHEN app LIKE ?1 || '%' THEN app NOT IN (SELECT ?1 || name FROM servers)
			WHEN app LIKE ?2 || '%' THEN app NOT IN (SELECT ?2 || name FROM repositories)
			ELSE last_seen < ?3 END`, serverPrefix, repositoryPrefix, before.Unix())
		if err != nil {
			return err
		}
	}

	_, err := s.db.Exec(`DELETE FROM ignores WHERE app NOT IN (SELECT app FROM findings)`)
	return err
}

// MarkAlerted stops the findings from alerting.
func (s Store) MarkAlerted(records []Record) error {
	return s.mark(`UPDATE findings SET alerted = 1 WHERE app = ? AND cve = ? AND package = ?`, records)
}

// MarkSeen marks the findings as read.
func (s Store) MarkSeen(records []Record) error {
	return s.mark(`UPDATE findings SET seen = 1 WHERE app = ? AND cve = ? AND package = ?`, records)
}

func (s Store) mark(update string, records []Record) error {
	return s.inTransaction(func(tx *sql.Tx) error {
		for _, r := range records {
			if _, err := tx.Exec(update, r.App, r.ID, r.Package); err != nil {
				return err
			}
		}
		return nil
	})
}
