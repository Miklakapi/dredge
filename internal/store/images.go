package store

import "time"

// Image is one image of an app, as the last scan of the app left it.
type Image struct {
	App      string
	Name     string
	Packages int       // How much was recognized inside.
	Failed   bool      // It was not scanned.
	Digest   string    // Empty when the image has none.
	Source   string    // The address of the project, empty when the image does not say.
	Version  string    // What the image says its version is, empty when it does not say.
	LastSeen time.Time // Older than the last scan when the app is gone.
}

// Problem tells why silence about the image means nothing. Empty when it was checked.
func (i Image) Problem() string {
	switch {
	case i.Failed:
		return "not scanned"
	case i.Packages == 0:
		return "nothing recognized inside"
	}

	return ""
}

// Gone returns the apps that the last scan did not see, so they run no more.
// A server that was off keeps its older result and is never gone.
func Gone(images []Image, lastScan time.Time) map[string]bool {
	apps := map[string]bool{}
	for _, image := range images {
		old := !IsServer(image.App) && image.LastSeen.Before(lastScan.Truncate(time.Second))
		if before, known := apps[image.App]; !known || before {
			apps[image.App] = old
		}
	}

	return apps
}

// SaveImages replaces the images of an app with the ones it runs now.
func (s Store) SaveImages(app string, images []Image, now time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM images WHERE app = ?`, app); err != nil {
		return err
	}

	for _, image := range images {
		// Containers of an app can run two builds under one name.
		_, err := tx.Exec(`
			INSERT INTO images (app, name, packages, failed, last_seen, digest, source, version)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET failed = max(failed, excluded.failed)`,
			app, image.Name, image.Packages, image.Failed, now.Unix(), image.Digest, image.Source, image.Version)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// Images of all remembered apps, sorted by app and name.
func (s Store) Images() ([]Image, error) {
	rows, err := s.db.Query(`
		SELECT app, name, packages, failed, last_seen, digest, source, version FROM images ORDER BY app, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var images []Image
	for rows.Next() {
		var image Image
		var lastSeen int64
		if err := rows.Scan(&image.App, &image.Name, &image.Packages, &image.Failed, &lastSeen,
			&image.Digest, &image.Source, &image.Version); err != nil {
			return nil, err
		}
		image.LastSeen = time.Unix(lastSeen, 0)
		images = append(images, image)
	}

	return images, rows.Err()
}
