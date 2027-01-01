// Package dependencies reads which packages a project asks for itself, and which versions it uses.
package dependencies

import (
	"io/fs"
	"path"
	"slices"
)

// Where the package of a dependency comes from.
const (
	Go  = "go"
	Npm = "npm"
)

// Dependency is a package that a project lists itself, unlike one which comes with another.
type Dependency struct {
	Ecosystem string // Go or Npm.
	Name      string
	Version   string // The one in use.
}

// Skipped tells a directory of code that others wrote, or of samples for tests.
func Skipped(dir string) bool {
	return slices.Contains([]string{".git", "node_modules", "vendor", "testdata"}, dir)
}

// Direct dependencies of all projects among the files, and what could not be told about them.
func Direct(files fs.FS) (found []Dependency, problems []string, err error) {
	err = fs.WalkDir(files, ".", func(file string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && Skipped(entry.Name()):
			return fs.SkipDir
		// A link may lead out of the repository.
		case !entry.Type().IsRegular():
			return nil
		}

		var read func(fs.FS, string) ([]Dependency, []string, error)
		switch path.Base(file) {
		case "go.mod":
			read = goModules
		case "package.json":
			read = npmPackages
		default:
			return nil
		}

		listed, unknown, err := read(files, file)
		found = append(found, listed...)
		problems = append(problems, unknown...)
		return err
	})

	slices.SortFunc(found, compare)
	return slices.Compact(found), problems, err
}
