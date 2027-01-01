package scanner

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

// ScanRepository checks the dependencies that the project in dir lists, and the Go it uses.
// The report tells what could not be checked.
func (s Scanner) ScanRepository(ctx context.Context, dir string) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	project, err := readProject(os.DirFS(dir))
	if err != nil {
		return Report{}, err
	}

	report, err := s.check(ctx, func(sbom string) (naming, error) {
		_, err := s.run(ctx, "syft", "dir:"+dir, "--quiet", "--output", "syft-json="+sbom)
		return ownName, err
	})
	if err != nil {
		return Report{}, err
	}

	for _, version := range project.goVersions {
		findings, err := s.standardLibrary(ctx, version)
		if err != nil {
			return Report{}, err
		}
		report.Findings = unique(append(report.Findings, findings...))
	}
	report.Packages += len(project.goVersions)
	report.Unchecked = project.unchecked

	return report, nil
}

// Syft does not see it in go.mod, as it comes with Go itself.
func (s Scanner) standardLibrary(ctx context.Context, version string) ([]Finding, error) {
	matches, err := s.run(ctx, "grype", "pkg:golang/stdlib@"+version, "--quiet", "--output", "json")
	if err != nil {
		return nil, err
	}

	return parseFindings(matches, ownName)
}

// project is what Syft does not tell about the files of a repository.
type project struct {
	goVersions []string
	unchecked  []string // Dependencies without an exact version, which Syft leaves out silently.
}

// Directories of code that others wrote, and of samples for tests.
var skipped = []string{".git", "node_modules", "vendor", "testdata"}

func readProject(files fs.FS) (project, error) {
	var found project

	err := fs.WalkDir(files, ".", func(file string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && slices.Contains(skipped, entry.Name()):
			return fs.SkipDir
		// A link may lead out of the repository.
		case !entry.Type().IsRegular():
			return nil
		}

		return found.read(files, file)
	})
	slices.Sort(found.goVersions)
	found.goVersions = slices.Compact(found.goVersions)

	return found, err
}

var requirementsFile = regexp.MustCompile(`requirements.*\.txt$`)

func (p *project) read(files fs.FS, file string) error {
	name, dir := path.Base(file), path.Dir(file)
	locked := func(locks ...string) bool { return hasAny(files, dir, locks) }

	var check func(content []byte)

	switch {
	case name == "go.mod":
		check = func(content []byte) { p.goVersions = append(p.goVersions, goVersion(content)...) }
	case name == "package.json" && !locked("package-lock.json", "yarn.lock", "pnpm-lock.yaml"):
		check = p.whenListed(file, listsNodePackages)
	case name == "composer.json" && !locked("composer.lock"):
		check = p.whenListed(file, listsPHPPackages)
	case (name == "pyproject.toml" || name == "Pipfile") && !locked(pythonLocks...) && !locked("requirements.txt"):
		check = p.whenListed(file, listsPythonPackages)
	case requirementsFile.MatchString(name) && !locked(pythonLocks...):
		check = func(content []byte) {
			if count := unpinned(content); count > 0 {
				p.unchecked = append(p.unchecked, fmt.Sprintf("%s: %d without an exact version", file, count))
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

	return nil
}

func (p *project) whenListed(file string, lists func([]byte) bool) func([]byte) {
	return func(content []byte) {
		if lists(content) {
			p.unchecked = append(p.unchecked, file+": no lockfile")
		}
	}
}

var pythonLocks = []string{"poetry.lock", "uv.lock", "pdm.lock", "Pipfile.lock"}

// hasAny looks also above dir, where the lockfile of a workspace is.
func hasAny(files fs.FS, dir string, names []string) bool {
	for _, name := range names {
		if _, err := fs.Stat(files, path.Join(dir, name)); err == nil {
			return true
		}
	}

	return dir != "." && hasAny(files, path.Dir(dir), names)
}

var (
	toolchainLine = regexp.MustCompile(`(?m)^toolchain\s+go(\d[\w.-]*)`)
	goLine        = regexp.MustCompile(`(?m)^go\s+(\d[\w.-]*)`)
)

// The toolchain is what builds the project, the go line only the oldest Go that can.
func goVersion(goMod []byte) []string {
	for _, line := range []*regexp.Regexp{toolchainLine, goLine} {
		if match := line.FindSubmatch(goMod); match != nil {
			return []string{string(match[1])}
		}
	}

	return nil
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
var pythonDependencies = regexp.MustCompile(`(?m)^\s*(dependencies\s*=\s*\[\s*["']|\[(tool\.poetry\.dependencies|packages)\])`)

func listsPythonPackages(content []byte) bool {
	return pythonDependencies.Match(content)
}

// unpinned counts the lines of requirements.txt that allow more than one version.
func unpinned(content []byte) int {
	count := 0
	for line := range strings.Lines(string(content)) {
		line, _, _ = strings.Cut(strings.TrimSpace(line), "#")
		// Lines starting with "-" are options, like another file to read.
		if line != "" && !strings.HasPrefix(line, "-") && !strings.Contains(line, "==") {
			count++
		}
	}

	return count
}
