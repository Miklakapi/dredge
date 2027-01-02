package scanner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/Miklakapi/dredge/internal/dependencies"
	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"
)

// ScanRepository checks the dependencies that the project in dir lists, and the Go it uses.
// The report tells what could not be checked.
func (s Scanner) ScanRepository(ctx context.Context, dir string) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Unlike os.DirFS it does not follow a link which leads out of the repository.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Report{}, err
	}
	defer root.Close()

	project, err := readProject(root.FS())
	if err != nil {
		return Report{}, err
	}

	report, err := s.check(ctx, func(sbom string) (naming, error) {
		_, err := s.run(ctx, "syft", "dir:"+dir, "--quiet", "--exclude", "./**/testdata/**", "--output", "syft-json="+sbom)
		return ownName, err
	})
	if err != nil {
		return Report{}, err
	}

	findings, err := s.match(ctx, project.unseen)
	if err != nil {
		return Report{}, err
	}
	report.Findings = unique(append(report.Findings, findings...))
	report.Packages += len(project.unseen)
	report.Unchecked = project.unchecked

	return report, nil
}

// match asks Grype about packages given by their purls.
func (s Scanner) match(ctx context.Context, purls []string) ([]Finding, error) {
	if len(purls) == 0 {
		return nil, nil
	}
	list, err := os.CreateTemp("", "dredge-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(list.Name())
	_, err = list.WriteString(strings.Join(purls, "\n"))
	if err := errors.Join(err, list.Close()); err != nil {
		return nil, err
	}

	matches, err := s.run(ctx, "grype", "purl:"+list.Name(), "--quiet", "--output", "json")
	if err != nil {
		return nil, err
	}

	return parseFindings(matches, ownName)
}

// project is what Syft does not tell about the files of a repository.
type project struct {
	unseen    []string // Purls of what Syft does not list.
	unchecked []string // Dependencies without an exact version, which Syft leaves out silently.
	broken    error
}

func readProject(files fs.FS) (project, error) {
	var found project

	err := fs.WalkDir(files, ".", func(file string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && dependencies.Skipped(entry.Name()):
			return fs.SkipDir
		// A link may lead out of the repository.
		case !entry.Type().IsRegular():
			return nil
		}

		return found.read(files, file)
	})
	slices.Sort(found.unseen)
	found.unseen = slices.Compact(found.unseen)

	return found, err
}

func (p *project) read(files fs.FS, file string) error {
	name, dir := path.Base(file), path.Dir(file)
	locked := func(locks ...string) bool { return hasAny(files, dir, locks) }
	// Of the Python tools only uv has workspaces, with one lockfile above the projects.
	pythonLocked := func() bool { return locked(pythonLocks...) || hasAbove(files, dir, "uv.lock") }

	var check func(content []byte)

	switch {
	case lockfiles[name] != nil:
		check = p.whenReadable(file, lockfiles[name])
	// It comes with Go itself.
	case name == "go.mod":
		check = func(content []byte) {
			// Syft takes a broken one for an empty one too.
			if _, err := modfile.Parse(file, content, nil); err != nil {
				p.broken = fmt.Errorf("%s cannot be read: %w", file, err)
			}
			if version := dependencies.GoVersion(content); version != "" {
				p.unseen = append(p.unseen, "pkg:golang/stdlib@"+version)
			}
		}
	case name == "package.json":
		isLocked, err := dependencies.NodeLocked(files, dir)
		if err != nil || isLocked {
			return err
		}
		check = p.whenListed(file, listsNodePackages)
	case name == "composer.json" && !locked("composer.lock"):
		check = p.whenListed(file, listsPHPPackages)
	case (name == "pyproject.toml" || name == "Pipfile") && !pythonLocked() && !locked("requirements.txt"):
		check = p.whenListed(file, listsPythonPackages)
	case dependencies.RequirementsFile(file) && !pythonLocked():
		check = func(content []byte) {
			// Syft reads only the files with "requirements" in their names.
			if !strings.Contains(name, "requirements") {
				for _, pinned := range dependencies.PinnedRequirements(content) {
					p.unseen = append(p.unseen, "pkg:pypi/"+pinned.Name+"@"+pinned.Version)
				}
			}
			if count := unpinned(content); count > 0 {
				p.unchecked = append(p.unchecked, fmt.Sprintf("%s: %d without an exact version", file, count))
			}
			for _, other := range unreadIncludes(dir, content) {
				p.unchecked = append(p.unchecked, fmt.Sprintf("%s: includes %s, which is not read", file, other))
			}
		}
	default:
		return nil
	}
	content, err := fs.ReadFile(files, file)
	if err != nil {
		return err
	}
	check(content)

	return p.broken
}

// Syft takes a broken lockfile for an empty one, which would remove the findings.
var lockfiles = map[string]func(content []byte) ([]string, error){
	"package-lock.json": readJSON,
	"Pipfile.lock":      readJSON,
	"composer.lock":     composerDev,
	"pnpm-lock.yaml":    readYAML,
	"poetry.lock":       readTOML,
	"uv.lock":           readTOML,
	"pdm.lock":          readTOML,
}

func (p *project) whenReadable(file string, read func([]byte) ([]string, error)) func([]byte) {
	return func(content []byte) {
		unseen, err := read(content)
		if err != nil {
			p.broken = fmt.Errorf("%s cannot be read: %w", file, err)
		}
		p.unseen = append(p.unseen, unseen...)
	}
}

func readJSON(content []byte) ([]string, error) {
	return nil, json.Unmarshal(content, new(any))
}

func readYAML(content []byte) ([]string, error) {
	return nil, yaml.Unmarshal(content, new(any))
}

func readTOML(content []byte) ([]string, error) {
	return nil, toml.Unmarshal(content, new(map[string]any))
}

// Syft leaves out what Composer installs for development only.
func composerDev(content []byte) ([]string, error) {
	var lock struct {
		Dev []struct{ Name, Version string } `json:"packages-dev"`
	}
	err := json.Unmarshal(content, &lock)

	var purls []string
	for _, p := range lock.Dev {
		purls = append(purls, "pkg:composer/"+p.Name+"@"+p.Version)
	}

	return purls, err
}

func (p *project) whenListed(file string, lists func([]byte) bool) func([]byte) {
	return func(content []byte) {
		if lists(content) {
			p.unchecked = append(p.unchecked, file+": no lockfile")
		}
	}
}

var pythonLocks = []string{"poetry.lock", "uv.lock", "pdm.lock", "Pipfile.lock"}

func hasAny(files fs.FS, dir string, names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		_, err := fs.Stat(files, path.Join(dir, name))
		return err == nil
	})
}

// hasAbove looks also in the directories above dir.
func hasAbove(files fs.FS, dir, name string) bool {
	return hasAny(files, dir, []string{name}) || dir != "." && hasAbove(files, path.Dir(dir), name)
}

func listsNodePackages(content []byte) bool {
	var manifest struct{ Dependencies, DevDependencies map[string]any }

	// A broken one cannot be checked either.
	return json.Unmarshal(content, &manifest) != nil || len(manifest.Dependencies)+len(manifest.DevDependencies) > 0
}

// Names without "/" are PHP itself and its extensions.
func listsPHPPackages(content []byte) bool {
	var manifest struct {
		Require    map[string]any
		RequireDev map[string]any `json:"require-dev"`
	}
	if json.Unmarshal(content, &manifest) != nil {
		return true
	}

	for _, packages := range []map[string]any{manifest.Require, manifest.RequireDev} {
		for name := range packages {
			if strings.Contains(name, "/") {
				return true
			}
		}
	}

	return false
}

// A list of dependencies in pyproject.toml, or a section of them in it or in a Pipfile.
var pythonDependencies = regexp.MustCompile(`(?m)^\s*(dependencies\s*=\s*\[\s*["']|\[(packages|dev-packages|dependency-groups|project\.optional-dependencies|tool\.poetry\.(group\.[\w-]+\.)?(dev-)?dependencies)\])`)

func listsPythonPackages(content []byte) bool {
	return pythonDependencies.Match(content)
}

// unpinned counts the lines of requirements.txt that allow more than one version.
func unpinned(content []byte) int {
	count := 0
	for line := range strings.Lines(string(content)) {
		line, _, _ = strings.Cut(strings.TrimSpace(line), "#")
		switch {
		case line == "":
		// Lines starting with "-" are options, of which an editable address installs a package.
		case strings.HasPrefix(line, "-"):
			if includes := strings.HasPrefix(line, "-e") || strings.HasPrefix(line, "--editable"); includes && strings.Contains(line, "://") {
				count++
			}
		case dependencies.PinnedVersion(line) == "":
			count++
		}
	}

	return count
}

var includeLine = regexp.MustCompile(`(?m)^\s*(?:-r|--requirement)[ =]*([^\s#]+)`)

// unreadIncludes are the files taken in by this one which are not lists for pip by their names.
func unreadIncludes(dir string, content []byte) (unread []string) {
	for _, include := range includeLine.FindAllSubmatch(content, -1) {
		if other := path.Join(dir, string(include[1])); !dependencies.RequirementsFile(other) {
			unread = append(unread, other)
		}
	}

	return unread
}
