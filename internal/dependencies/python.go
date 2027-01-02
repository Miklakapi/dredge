package dependencies

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const publicIndex = "pypi.org"

// A line of requirements.txt, or of the dependencies in pyproject.toml: name[extras] and versions.
var requirement = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*(?:==\s*([A-Za-z0-9.!+_-]+)(?:[\s;,#\\]|$))?`)

// wanted are the packages by their normalized names, with the version where the manifest pins one.
type wanted map[string]string

func (w wanted) add(line string) {
	if match := requirement.FindStringSubmatch(line); match != nil {
		w[normalize(match[1])] = match[2]
	}
}

var separators = regexp.MustCompile(`[-_.]+`)

// Python takes Flask_SQLAlchemy and flask-sqlalchemy for the same package.
func normalize(name string) string {
	return separators.ReplaceAllString(strings.ToLower(name), "-")
}

var indexOption = regexp.MustCompile(`(?m)^\s*(?:-i|--index-url|--extra-index-url)[ =]+(\S+)`)

// PinnedVersion of a requirement, empty when it allows more than one, as 4.* does.
func PinnedVersion(line string) string {
	if match := requirement.FindStringSubmatch(line); match != nil {
		return match[2]
	}

	return ""
}

// PinnedRequirements are the lines of a list for pip which allow one version only.
func PinnedRequirements(content []byte) (pinned []Dependency) {
	asked := wanted{}
	for line := range strings.Lines(string(content)) {
		asked.add(line)
	}
	for _, name := range slices.Sorted(maps.Keys(asked)) {
		if asked[name] != "" {
			pinned = append(pinned, Dependency{Pypi, name, asked[name]})
		}
	}

	return pinned
}

func requirements(files fs.FS, file string) ([]Dependency, []string, error) {
	content, err := fs.ReadFile(files, file)
	if err != nil {
		return nil, nil, err
	}
	// Which package comes from which index is not written down, so none is asked about.
	for _, index := range indexOption.FindAllSubmatch(content, -1) {
		if !strings.Contains(string(index[1]), publicIndex) {
			return nil, []string{file + " uses a private index"}, nil
		}
	}

	asked := wanted{}
	for line := range strings.Lines(string(content)) {
		asked.add(line)
	}

	return pinned(files, path.Dir(file), asked)
}

type pyproject struct {
	Project struct {
		Dependencies         []string
		OptionalDependencies map[string][]string `toml:"optional-dependencies"`
	}
	Groups map[string][]any `toml:"dependency-groups"`
	Tool   struct {
		Poetry struct {
			Dependencies    map[string]any
			DevDependencies map[string]any `toml:"dev-dependencies"`
			Group           map[string]struct{ Dependencies map[string]any }
			Source          []index
		}
		Pdm struct{ Source []index }
		Uv  struct{ Index []index }
	}
}

type index struct{ URL string }

// Poetry names the public index without an address.
func (p pyproject) privateIndex() bool {
	return slices.ContainsFunc(slices.Concat(p.Tool.Poetry.Source, p.Tool.Pdm.Source, p.Tool.Uv.Index), func(i index) bool {
		return i.URL != "" && !strings.Contains(i.URL, publicIndex)
	})
}

func pyprojectPackages(files fs.FS, file string) ([]Dependency, []string, error) {
	content, err := fs.ReadFile(files, file)
	if err != nil {
		return nil, nil, err
	}
	var manifest pyproject
	if toml.Unmarshal(content, &manifest) != nil {
		return nil, []string{file + " cannot be read"}, nil
	}
	// The locks of poetry and uv name the index of each package, without them none is asked about.
	if manifest.privateIndex() && !hasAny(files, path.Dir(file), "poetry.lock", "uv.lock") {
		return nil, []string{file + " uses a private index"}, nil
	}

	asked := wanted{}
	for _, line := range manifest.Project.Dependencies {
		asked.add(line)
	}
	for _, lines := range manifest.Project.OptionalDependencies {
		for _, line := range lines {
			asked.add(line)
		}
	}
	for _, group := range manifest.Groups {
		for _, entry := range group {
			if line, ok := entry.(string); ok {
				asked.add(line)
			}
		}
	}
	poetry := manifest.Tool.Poetry
	tables := []map[string]any{poetry.Dependencies, poetry.DevDependencies}
	for _, group := range poetry.Group {
		tables = append(tables, group.Dependencies)
	}
	for _, table := range tables {
		for name := range table {
			if name != "python" {
				asked[normalize(name)] = ""
			}
		}
	}

	return pinned(files, path.Dir(file), asked)
}

func pipfilePackages(files fs.FS, file string) ([]Dependency, []string, error) {
	content, err := fs.ReadFile(files, file)
	if err != nil {
		return nil, nil, err
	}
	var manifest struct {
		Packages    map[string]any
		DevPackages map[string]any `toml:"dev-packages"`
	}
	if toml.Unmarshal(content, &manifest) != nil {
		return nil, []string{file + " cannot be read"}, nil
	}

	asked := wanted{}
	for name := range manifest.Packages {
		asked[normalize(name)] = ""
	}
	for name := range manifest.DevPackages {
		asked[normalize(name)] = ""
	}

	return pinned(files, path.Dir(file), asked)
}

func hasAny(files fs.FS, dir string, names ...string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		_, err := fs.Stat(files, path.Join(dir, name))
		return err == nil
	})
}

// locked is a package of a lockfile. From is empty when it is the public index.
type locked struct{ version, from string }

// pinned gives each wanted package the version of the lockfile, else the one of the manifest.
// Without either the scan already tells that it cannot be checked.
func pinned(files fs.FS, dir string, asked wanted) (found []Dependency, problems []string, err error) {
	locks, err := pythonLock(files, dir)
	if err != nil {
		return nil, nil, err
	}

	for _, name := range slices.Sorted(maps.Keys(asked)) {
		installed := locks[name]
		switch version := installed.version; {
		case installed.from != "":
			problems = append(problems, name+" comes from a private index")
		case version != "":
			found = append(found, Dependency{Pypi, name, version})
		case asked[name] != "":
			found = append(found, Dependency{Pypi, name, asked[name]})
		}
	}

	return found, problems, nil
}

// pythonLock reads the lockfile of poetry, uv, pdm or pipenv in dir, whichever is there.
func pythonLock(files fs.FS, dir string) (map[string]locked, error) {
	for _, name := range []string{"poetry.lock", "uv.lock", "pdm.lock", "Pipfile.lock"} {
		content, err := fs.ReadFile(files, path.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}

		if name == "Pipfile.lock" {
			return pipenvLock(content), nil
		}
		return tomlLock(content), nil
	}

	return nil, nil
}

func tomlLock(content []byte) map[string]locked {
	var lock struct {
		Package []struct {
			Name, Version string
			// Poetry names only other sources than the public index, uv names all.
			Source struct{ Type, URL, Registry, Git string }
		}
	}
	// The scan fails on a broken one and tells.
	_ = toml.Unmarshal(content, &lock)

	packages := map[string]locked{}
	for _, p := range lock.Package {
		from := p.Source.URL + p.Source.Registry + p.Source.Git
		if strings.Contains(from, publicIndex) {
			from = ""
		}
		packages[normalize(p.Name)] = locked{p.Version, from}
	}

	return packages
}

func pipenvLock(content []byte) map[string]locked {
	var lock struct {
		Meta struct {
			Sources []struct{ Name, URL string }
		} `json:"_meta"`
		Default, Develop map[string]struct{ Version, Index string }
	}
	_ = json.Unmarshal(content, &lock)

	private := map[string]string{}
	for _, source := range lock.Meta.Sources {
		if !strings.Contains(source.URL, publicIndex) {
			private[source.Name] = source.URL
		}
	}

	packages := map[string]locked{}
	for _, section := range []map[string]struct{ Version, Index string }{lock.Default, lock.Develop} {
		for name, p := range section {
			packages[normalize(name)] = locked{strings.TrimPrefix(p.Version, "=="), private[p.Index]}
		}
	}

	return packages
}
