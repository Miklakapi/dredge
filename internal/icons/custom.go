package icons

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// ErrName is returned for a name which no app can have.
var ErrName = errors.New("not a name of an app")

// A container may have capital letters in its name, unlike anything in the collection.
var appName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// Upload keeps a picture given by the user, which wins over the one of the collection.
func (i Icons) Upload(app string, icon []byte) error {
	if !appName.MatchString(app) {
		return ErrName
	}

	if err := os.MkdirAll(filepath.Dir(i.customFile(app)), 0o755); err != nil {
		return err
	}

	return os.WriteFile(i.customFile(app), icon, 0o644)
}

// Remove forgets the picture given by the user.
func (i Icons) Remove(app string) error {
	if !appName.MatchString(app) {
		return ErrName
	}

	err := os.Remove(i.customFile(app))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

// Uploaded returns the apps with a picture given by the user, sorted.
func (i Icons) Uploaded() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(i.dir, "custom"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	apps := []string{}
	for _, entry := range entries {
		apps = append(apps, entry.Name())
	}

	return apps, nil
}

func (i Icons) uploaded(app string) bool {
	_, err := os.Stat(i.customFile(app))

	return err == nil
}

func (i Icons) customFile(app string) string {
	return filepath.Join(i.dir, "custom", app)
}
