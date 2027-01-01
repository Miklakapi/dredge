// Package dependencies reads which packages a project asks for itself, and which versions it uses.
package dependencies

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
)

// Where the package of a dependency comes from.
const (
	Go       = "go"
	Npm      = "npm"
	Pypi     = "pypi"
	Composer = "composer"
)

// Dependency is a package that a project lists itself, unlike one which comes with another.
type Dependency struct {
	Ecosystem string // One of the above.
	Name      string
	Version   string // The one in use.
}

var requirementsFile = regexp.MustCompile(`requirements.*\.txt$`)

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
		switch name := path.Base(file); {
		case name == "go.mod":
			read = goModules
		case name == "package.json":
			read = npmPackages
		case name == "composer.json":
			read = composerPackages
		case name == "pyproject.toml":
			read = pyprojectPackages
		case name == "Pipfile":
			read = pipfilePackages
		case requirementsFile.MatchString(name):
			read = requirements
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
