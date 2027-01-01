package dependencies

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
)

type composerPackage struct {
	Name, Version string
	// Where Composer tells about an install, so the registry which the package is from.
	NotificationURL string `json:"notification-url"`
}

func composerPackages(files fs.FS, file string) (found []Dependency, problems []string, err error) {
	var manifest struct {
		Require    map[string]string
		RequireDev map[string]string `json:"require-dev"`
	}
	if readable, err := readJSON(files, file, &manifest); err != nil || !readable {
		return nil, []string{file + " cannot be read"}, err
	}

	var lock struct {
		Packages    []composerPackage
		PackagesDev []composerPackage `json:"packages-dev"`
	}
	// Without a lock the scan already tells that nothing was checked.
	if _, err := readJSON(files, path.Join(path.Dir(file), "composer.lock"), &lock); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return nil, nil, err
	}

	asked := slices.Collect(maps.Keys(manifest.Require))
	asked = append(asked, slices.Collect(maps.Keys(manifest.RequireDev))...)
	slices.Sort(asked)

	for _, installed := range append(lock.Packages, lock.PackagesDev...) {
		switch {
		case !slices.ContainsFunc(asked, func(name string) bool { return strings.EqualFold(name, installed.Name) }):
		// Its name is not to be told to the public registry.
		case !strings.Contains(installed.NotificationURL, "packagist.org"):
			problems = append(problems, installed.Name+" comes from a private registry")
		// A branch, like dev-main.
		case strings.HasPrefix(installed.Version, "dev-"):
			problems = append(problems, installed.Name+" is not at a release")
		default:
			found = append(found, Dependency{Composer, installed.Name, installed.Version})
		}
	}

	return found, problems, nil
}

// readJSON tells whether the file holds what is expected. The error is of reading it.
func readJSON(files fs.FS, file string, value any) (bool, error) {
	content, err := fs.ReadFile(files, file)
	if err != nil {
		return false, err
	}

	return json.Unmarshal(content, value) == nil, nil
}
