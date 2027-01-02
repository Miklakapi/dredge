package dependencies

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestPrivatePackagesAreNotAskedAbout(t *testing.T) {
	file := func(content string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(content)} }

	found, problems, err := Direct(fstest.MapFS{
		"npm/package.json": file(`{"dependencies": {"open": "^1.0.0", "ours": "^1.0.0"}}`),
		"npm/package-lock.json": file(`{"packages": {
			"node_modules/open": {"version": "1.0.0", "resolved": "https://registry.npmjs.org/open/-/open-1.0.0.tgz"},
			"node_modules/ours": {"version": "1.0.0", "resolved": "https://npm.example.com/ours-1.0.0.tgz"}}}`),
		"yarn/package.json": file(`{"dependencies": {"wide": "^2.0.0", "theirs": "^2.0.0"}}`),
		"yarn/yarn.lock": file(`wide@^2.0.0:
  version "2.0.0"
  resolved "https://registry.yarnpkg.com/wide/-/wide-2.0.0.tgz"

theirs@^2.0.0:
  version "2.0.0"
  resolved "https://npm.example.com/theirs-2.0.0.tgz"
`),
		"berry/package.json": file(`{"dependencies": {"@secret/tool": "^1.0.0", "known": "^1.0.0"}}`),
		"berry/yarn.lock":    file("\"@secret/tool@npm:^1.0.0\":\n  version: 1.0.0\n\n\"known@npm:^1.0.0\":\n  version: 1.0.0\n"),
		"berry/.yarnrc.yml":  file("npmScopes:\n  secret:\n    npmRegistryServer: \"https://npm.example.com\"\n"),
		"py/pyproject.toml": file(`[project]
dependencies = ["secret==1.0"]

[[tool.pdm.source]]
name = "ours"
url = "https://pypi.example.com/simple"
`),
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []Dependency{{Npm, "known", "1.0.0"}, {Npm, "open", "1.0.0"}, {Npm, "wide", "2.0.0"}}
	if !slices.Equal(found, want) {
		t.Errorf("found = %v, want %v", found, want)
	}
	wantProblems := []string{"@secret/tool comes from a private registry", "ours comes from a private registry", "py/pyproject.toml uses a private index", "theirs comes from a private registry"}
	if !slices.Equal(problems, wantProblems) {
		t.Errorf("problems = %q, want %q", problems, wantProblems)
	}
}
