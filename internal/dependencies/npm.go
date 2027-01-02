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

	"gopkg.in/yaml.v3"
)

// lock tells how a package of package.json is installed, nothing when it does not say.
type lock func(name, wanted string) locked

// The locks of npm, pnpm and yarn. Without one the scan already tells that nothing was checked.
var locks = []struct {
	file string
	read func(content []byte, project string) (lock, error)
}{
	{"package-lock.json", npmLock},
	{"pnpm-lock.yaml", pnpmLock},
	{"yarn.lock", yarnLock},
}

func npmPackages(files fs.FS, file string) (found []Dependency, problems []string, err error) {
	var manifest struct{ Dependencies, DevDependencies map[string]string }
	content, err := fs.ReadFile(files, file)
	if err != nil {
		return nil, nil, err
	}
	if json.Unmarshal(content, &manifest) != nil {
		return nil, []string{file + " cannot be read"}, nil
	}

	installed, err := lockOf(files, path.Dir(file))
	if err != nil || installed == nil {
		return nil, nil, err
	}
	private := privateScopes(files, path.Dir(file))

	all := maps.Clone(manifest.Dependencies)
	if all == nil {
		all = map[string]string{}
	}
	maps.Copy(all, manifest.DevDependencies)

	for _, name := range slices.Sorted(maps.Keys(all)) {
		scope, _, _ := strings.Cut(name, "/")
		switch release := installed(name, all[name]); {
		// A file, a link, a git address or another name, not a release of this package.
		case strings.ContainsAny(all[name], ":/") || release.version == "":
		// Its name is not to be told to the public registry.
		case private[""] || private[scope] || release.from != "":
			problems = append(problems, name+" comes from a private registry")
		default:
			found = append(found, Dependency{Npm, name, release.version})
		}
	}

	return found, problems, nil
}

// NodeLocked tells whether a lockfile says what the project in dir installs.
func NodeLocked(files fs.FS, dir string) (bool, error) {
	found, err := lockOf(files, dir)
	return found != nil, err
}

// lockOf the project in dir, which in a workspace lies above it. Nil when there is none.
func lockOf(files fs.FS, dir string) (lock, error) {
	for above := dir; ; above = path.Dir(above) {
		for _, l := range locks {
			content, err := fs.ReadFile(files, path.Join(above, l.file))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}

			project := strings.TrimPrefix(strings.TrimPrefix(dir, above), "/")
			if above == "." && dir != "." {
				project = dir
			}
			found, err := l.read(content, project)
			if found != nil || err != nil {
				return found, err
			}
		}
		if above == "." {
			return nil, nil
		}
	}
}

type release struct{ Version, Resolved string }

func npmLock(content []byte, project string) (lock, error) {
	var file struct {
		Packages     map[string]release
		Dependencies map[string]release // Of the first version of the file.
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, nil // The scan fails on it and tells.
	}

	// A lock from above has to list the project, else it is about another one.
	if _, listed := file.Packages[project]; project != "" && !listed {
		return nil, nil
	}
	if file.Packages == nil {
		file.Packages = map[string]release{}
		for name, found := range file.Dependencies {
			file.Packages["node_modules/"+name] = found
		}
	}

	return func(name, _ string) locked {
		// A project of a workspace may have its own copy, else it shares the one of the root.
		for _, at := range []string{path.Join(project, "node_modules", name), path.Join("node_modules", name)} {
			if found, ok := file.Packages[at]; ok {
				return locked{found.Version, privateSource(found.Resolved)}
			}
		}
		return locked{}
	}, nil
}

type pnpmProject struct {
	Dependencies    map[string]struct{ Version string } `yaml:"dependencies"`
	DevDependencies map[string]struct{ Version string } `yaml:"devDependencies"`
}

func pnpmLock(content []byte, project string) (lock, error) {
	var file struct {
		pnpmProject `yaml:",inline"` // Without a workspace it is not under importers.
		Importers   map[string]pnpmProject
	}
	if err := yaml.Unmarshal(content, &file); err != nil {
		return nil, nil
	}
	own, ok := file.Importers[path.Join(".", project)]
	if !ok && project != "" {
		return nil, nil
	}
	if !ok {
		own = file.pnpmProject
	}

	// It names the registry of few packages only, so .npmrc has to tell about the others.
	return func(name, _ string) locked {
		version := own.Dependencies[name].Version
		if version == "" {
			version = own.DevDependencies[name].Version
		}
		// After "(" come the versions of its peers.
		version, _, _ = strings.Cut(version, "(")
		return locked{version: version}
	}, nil
}

// An entry of yarn.lock starts with the ranges it answers, and then tells its version.
var yarnEntry = regexp.MustCompile(`(?m)^([^\s#].*):\r?\n\s+version:? "?([^"\s]+)"?(?:\r?\n\s+resolved "([^"]+)")?`)

func yarnLock(content []byte, _ string) (lock, error) {
	releases := map[string]locked{}
	for _, entry := range yarnEntry.FindAllSubmatch(content, -1) {
		for asked := range strings.SplitSeq(string(entry[1]), ", ") {
			// Newer yarn names the registry before the range.
			releases[strings.Replace(strings.Trim(asked, `"`), "@npm:", "@", 1)] = locked{string(entry[2]), privateSource(string(entry[3]))}
		}
	}

	return func(name, wanted string) locked { return releases[name+"@"+wanted] }, nil
}

var publicRegistries = []string{"https://registry.npmjs.org/", "https://registry.yarnpkg.com/"}

// privateSource is empty for an address in a public registry, and for no address.
func privateSource(resolved string) string {
	public := func(registry string) bool { return strings.HasPrefix(resolved, registry) }
	if !strings.HasPrefix(resolved, "http") || slices.ContainsFunc(publicRegistries, public) {
		return ""
	}

	return resolved
}

var registryLine = regexp.MustCompile(`(?m)^\s*(?:(@[^:\s]+):)?registry\s*=\s*(\S+)`)

// privateScopes are those which .npmrc takes from another registry, "" standing for all packages.
func privateScopes(files fs.FS, dir string) map[string]bool {
	private := map[string]bool{}
	for _, at := range []string{path.Join(dir, ".npmrc"), ".npmrc"} {
		content, err := fs.ReadFile(files, at)
		if err != nil {
			continue
		}
		for _, line := range registryLine.FindAllSubmatch(content, -1) {
			if !strings.Contains(string(line[2]), "registry.npmjs.org") {
				private[string(line[1])] = true
			}
		}
	}

	return private
}
