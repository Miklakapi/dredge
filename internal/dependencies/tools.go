package dependencies

import (
	"io/fs"
	"regexp"
	"strings"
)

// What a project is built with, which its manifests do not list as packages.

var (
	toolchainLine = regexp.MustCompile(`(?m)^toolchain\s+go(\d[\w.-]*)`)
	goLine        = regexp.MustCompile(`(?m)^go\s+(\d[\w.-]*)`)
	minorOnly     = regexp.MustCompile(`^\d+\.\d+$`)
)

// GoVersion of a go.mod, empty when it names none. The toolchain is what builds the project,
// the go line only the oldest Go that can.
func GoVersion(goMod []byte) string {
	for _, line := range []*regexp.Regexp{toolchainLine, goLine} {
		if match := line.FindSubmatch(goMod); match != nil {
			version := string(match[1])
			// The first release of 1.27 is 1.27.0.
			if minorOnly.MatchString(version) {
				version += ".0"
			}
			return version
		}
	}

	return ""
}

var (
	dockerfile = regexp.MustCompile(`(?i)^((dockerfile|containerfile)(\..+)?|.+\.dockerfile)$`)
	argLine    = regexp.MustCompile(`(?im)^\s*ARG\s+(\w+)=["']?([^\s"']*)`)
	fromLine   = regexp.MustCompile(`(?im)^\s*FROM\s+(?:--\S+\s+)*(\S+)(?:\s+AS\s+(\S+))?`)
	variable   = regexp.MustCompile(`\$\{?(\w+)\}?`)
)

// baseImages are what the stages of a Dockerfile start from.
func baseImages(files fs.FS, file string) (found []Dependency, problems []string, err error) {
	content, err := fs.ReadFile(files, file)
	if err != nil {
		return nil, nil, err
	}

	defaults := map[string]string{}
	for _, arg := range argLine.FindAllSubmatch(content, -1) {
		defaults[string(arg[1])] = string(arg[2])
	}
	stages := map[string]bool{"scratch": true}

	for _, from := range fromLine.FindAllSubmatch(content, -1) {
		image := variable.ReplaceAllStringFunc(string(from[1]), func(used string) string {
			if value := defaults[variable.FindStringSubmatch(used)[1]]; value != "" {
				return value
			}
			return used
		})
		earlier := stages[strings.ToLower(image)]
		stages[strings.ToLower(string(from[2]))] = true

		switch {
		case earlier:
		case strings.Contains(image, "$"):
			problems = append(problems, file+": "+image+" is set only at the build")
		default:
			name, tag := splitImage(image)
			found = append(found, Dependency{Image, name, tag})
		}
	}

	return found, problems, nil
}

// splitImage leaves out the digest. The tag is empty when there is none.
func splitImage(image string) (name, tag string) {
	name, _, _ = strings.Cut(image, "@")
	// A ":" before the last "/" is of the port of a registry.
	if colon := strings.LastIndex(name, ":"); colon > strings.LastIndex(name, "/") {
		return name[:colon], name[colon+1:]
	}

	return name, ""
}

var (
	workflow = regexp.MustCompile(`^\.(github|gitea|forgejo)/workflows/[^/]+\.ya?ml$`)
	// After a commit hash a comment usually names its version.
	usesLine = regexp.MustCompile(`(?m)^\s*(?:-\s+)?uses:\s*["']?([^\s"'@#]+)@([^\s"'#]+)["']?(?:[ \t]*#[ \t]*(v?\d[\w.]*))?`)
	commit   = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// actions are the ones of other repositories that a workflow of CI runs, named by the
// address of the repository.
func actions(files fs.FS, file string) (found []Dependency, problems []string, err error) {
	content, err := fs.ReadFile(files, file)
	if err != nil {
		return nil, nil, err
	}

	for _, uses := range usesLine.FindAllSubmatch(content, -1) {
		name, version, comment := string(uses[1]), string(uses[2]), string(uses[3])
		// A directory of this repository, or an image.
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "docker:") {
			continue
		}
		if commit.MatchString(version) {
			version = comment
		}

		address, full := strings.CutPrefix(name, "https://")
		if !full {
			address = "github.com/" + name
		}
		// Only host, owner and repository, the rest is a directory in it.
		parts := strings.Split(address, "/")
		if len(parts) < 3 {
			continue
		}

		found = append(found, Dependency{Action, strings.Join(parts[:3], "/"), version})
	}

	return found, problems, nil
}
