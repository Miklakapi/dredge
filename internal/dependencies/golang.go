package dependencies

import (
	"cmp"
	"io/fs"
	"slices"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

func compare(a, b Dependency) int {
	return cmp.Or(cmp.Compare(a.Ecosystem, b.Ecosystem), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version))
}

func goModules(files fs.FS, file string) (found []Dependency, problems []string, err error) {
	content, err := fs.ReadFile(files, file)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := modfile.Parse(file, content, nil)
	if err != nil {
		return nil, []string{file + " cannot be read"}, nil
	}

	if version := GoVersion(content); version != "" {
		found = append(found, Dependency{GoItself, "go", version})
	}

	for _, require := range parsed.Require {
		name, version := require.Mod.Path, require.Mod.Version
		replaced := slices.ContainsFunc(parsed.Replace, func(r *modfile.Replace) bool { return r.Old.Path == name })

		switch {
		// A replaced module is taken from elsewhere, so its releases say nothing.
		case require.Indirect || replaced:
		case module.IsPseudoVersion(version):
			problems = append(problems, name+" is not at a release")
		default:
			found = append(found, Dependency{Go, name, version})
		}
	}

	return found, problems, nil
}
