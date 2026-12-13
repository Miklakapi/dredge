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
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	firstSeen, err := firstSeen(tx, app)
	if err != nil {
		return 0, err
	}

	if _, err := tx.Exec(`DELETE FROM findings WHERE app = ?`, app); err != nil {
		return 0, err
	}

	added := map[key]bool{}
	for _, f := range found {
		id := key{f.ID, f.Package}

		since, known := firstSeen[id]
		if !known {
			since = now.Unix()
			added[id] = true
		}

		// Two images of an app can share a package, the fixable and exploited one counts.
		_, err := tx.Exec(`
			INSERT INTO findings VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET
				fixed_in = max(fixed_in, excluded.fixed_in),
				exploited = max(exploited, excluded.exploited)`,
			app, f.ID, f.Package, f.Version, f.Image, f.Severity, f.FixedIn, f.Exploited, f.URL, since, now.Unix())
		if err != nil {
			return 0, err
		}
	}

	_, err = tx.Exec(`DELETE FROM ignores WHERE app = ?1 AND cve NOT IN (SELECT cve FROM findings WHERE app = ?1)`, app)
	if err != nil {
		return 0, err
	}

	return len(added), tx.Commit()
}

func firstSeen(tx *sql.Tx, app string) (map[key]int64, error) {
	rows, err := tx.Query(`SELECT cve, package, first_seen FROM findings WHERE app = ?`, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	seen := map[key]int64{}
	for rows.Next() {
		var id key
		var since int64
		if err := rows.Scan(&id.cve, &id.pkg, &since); err != nil {
			return nil, err
		}
		seen[id] = since
	}

	return seen, rows.Err()
}

// Findings returns everything, sorted by app and CVE.
func (s Store) Findings(now time.Time) ([]Record, error) {
	rows, err := s.db.Query(`
		SELECT f.app, f.cve, f.package, f.version, f.image, f.severity, f.fixed_in, f.exploited, f.url, f.first_seen,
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
			&since, &reason, &until, &untilFix)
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
func (s Store) Prune(before time.Time) error {
	if _, err := s.db.Exec(`DELETE FROM findings WHERE last_seen < ?`, before.Unix()); err != nil {
		return err
	}

	_, err := s.db.Exec(`DELETE FROM ignores WHERE app NOT IN (SELECT app FROM findings)`)
	return err
}
