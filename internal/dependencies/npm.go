package dependencies

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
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
			// yarn.lock does not list the projects of a workspace, its package.json does.
			if l.file == "yarn.lock" && project != "" && !inWorkspace(files, above, project) {
				continue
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

// inWorkspace tells whether the package.json in root takes the project for its own.
func inWorkspace(files fs.FS, root, project string) bool {
	content, err := fs.ReadFile(files, path.Join(root, "package.json"))
	if err != nil {
		return false
	}
	var manifest struct{ Workspaces json.RawMessage }
	if json.Unmarshal(content, &manifest) != nil {
		return false
	}
	// A list of patterns, or an object which holds it.
	var patterns []string
	if json.Unmarshal(manifest.Workspaces, &patterns) != nil {
		var object struct{ Packages []string }
		_ = json.Unmarshal(manifest.Workspaces, &object)
		patterns = object.Packages
	}

	return slices.ContainsFunc(patterns, func(pattern string) bool {
		pattern = path.Clean(pattern)
		if above, deep := strings.CutSuffix(pattern, "/**"); deep {
			return strings.HasPrefix(project, above+"/")
		}
		matched, _ := path.Match(pattern, project)
		return matched
	})
}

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

// YAMLDocuments of a file, of which yaml.Unmarshal reads only the first.
func YAMLDocuments(content []byte) (documents []yaml.Node, err error) {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	for {
		var document yaml.Node
		switch err := decoder.Decode(&document); {
		case errors.Is(err, io.EOF):
			return documents, nil
		case err != nil:
			return nil, err
		}
		// Only decoding into values tells about a key written twice.
		if err := document.Decode(new(any)); err != nil {
			return nil, err
		}
		documents = append(documents, document)
	}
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
	documents, err := YAMLDocuments(content)
	if err != nil || len(documents) == 0 {
		return nil, nil // The scan fails on a broken one and tells.
	}
	// pnpm may write one about itself first, the project is in the last.
	if err := documents[len(documents)-1].Decode(&file); err != nil {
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

// publicRegistry takes an address with or without the protocol and the last slash.
func publicRegistry(address string) bool {
	return strings.Contains(address, "registry.npmjs.org") || strings.Contains(address, "registry.yarnpkg.com")
}

// yarnRegistries by scope, "" for all packages.
func yarnRegistries(files fs.FS, file string) map[string]string {
	type registry struct {
		Server string `yaml:"npmRegistryServer"`
	}
	var config struct {
		registry `yaml:",inline"`
		Scopes   map[string]registry `yaml:"npmScopes"`
	}
	content, err := fs.ReadFile(files, file)
	if err != nil || yaml.Unmarshal(content, &config) != nil {
		return nil
	}

	registries := map[string]string{"": config.Server}
	for scope, of := range config.Scopes {
		registries["@"+scope] = of.Server
	}

	return registries
}

var registryLine = regexp.MustCompile(`(?m)^\s*(?:(@[^:\s]+):)?registry\s*=\s*(\S+)`)

// privateScopes are those which .npmrc or .yarnrc.yml take from another registry, "" standing
// for all packages.
func privateScopes(files fs.FS, dir string) map[string]bool {
	private := map[string]bool{}
	for _, at := range []string{path.Join(dir, ".npmrc"), ".npmrc"} {
		content, err := fs.ReadFile(files, at)
		if err != nil {
			continue
		}
		for _, line := range registryLine.FindAllSubmatch(content, -1) {
			if !publicRegistry(string(line[2])) {
				private[string(line[1])] = true
			}
		}
	}
	for _, at := range []string{path.Join(dir, ".yarnrc.yml"), ".yarnrc.yml"} {
		for scope, registry := range yarnRegistries(files, at) {
			if registry != "" && !publicRegistry(registry) {
				private[scope] = true
			}
		}
	}

	return private
}
