package dependencies

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestDirect(t *testing.T) {
	file := func(content string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(content)} }

	found, problems, err := Direct(fstest.MapFS{
		"go.mod": file(`module a

go 1.27

require (
	example.com/direct v1.2.0
	example.com/indirect v1.0.0 // indirect
	example.com/local v1.0.0
	example.com/commit v0.0.0-20240101000000-0123456789ab
)

replace example.com/local => ../local
`),
		"npm/package.json":      file(`{"dependencies": {"lodash": "^4", "local": "file:../x", "@own/lib": "^1"}}`),
		"npm/package-lock.json": file(`{"packages": {"node_modules/lodash": {"version": "4.17.15"}, "node_modules/@own/lib": {"version": "1.0.0"}}}`),
		"npm/.npmrc":            file("@own:registry=https://git.home/api/packages/me/npm/\n"),
		"yarn/package.json":     file(`{"devDependencies": {"vite": "^5.0.0", "@vue/cli": "~5.0.0"}}`),
		"yarn/yarn.lock":        file("\"@vue/cli@npm:~5.0.0\":\n  version: 5.0.8\n\nvite@^5.0.0, vite@^5.1.0:\n  version \"5.4.2\"\n"),
		"pnpm/package.json":     file(`{"dependencies": {"vue": "^3"}}`),
		"pnpm/pnpm-lock.yaml":   file("lockfileVersion: '9.0'\nimporters:\n  .:\n    dependencies:\n      vue:\n        specifier: ^3\n        version: 3.4.1(typescript@5.0.0)\n"),
		"ws/package-lock.json":  file(`{"packages": {"app": {}, "node_modules/zod": {"version": "3.0.0"}, "app/node_modules/zod": {"version": "3.22.0"}}}`),
		// The lock above does not list it, so it says nothing about it.
		"ws/apart/package.json": file(`{"dependencies": {"zod": "^4"}}`),
		"ws/app/package.json":   file(`{"dependencies": {"zod": "^3"}}`),
		"bare/package.json":     file(`{"dependencies": {"express": "^4"}}`),
		"testdata/go.mod":       file("module b\n\nrequire example.com/sample v1.0.0\n"),
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []Dependency{
		{Go, "example.com/direct", "v1.2.0"},
		{Npm, "@vue/cli", "5.0.8"},
		{Npm, "lodash", "4.17.15"},
		{Npm, "vite", "5.4.2"},
		{Npm, "vue", "3.4.1"},
		{Npm, "zod", "3.22.0"},
		{GoItself, "go", "1.27.0"},
	}
	slices.SortFunc(want, compare)
	if !slices.Equal(found, want) {
		t.Errorf("found = %v, want %v", found, want)
	}
	wantProblems := []string{"example.com/commit is not at a release", "@own/lib comes from a private registry"}
	if !slices.Equal(problems, wantProblems) {
		t.Errorf("problems = %q", problems)
	}
}

func TestWhatAProjectIsBuiltWith(t *testing.T) {
	file := func(content string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(content)} }

	found, problems, err := Direct(fstest.MapFS{
		"Dockerfile": file("ARG GO=1.27.5\nFROM --platform=$BUILDPLATFORM golang:${GO}-bookworm AS build\nFROM build AS test\n" +
			"FROM registry.home:5000/base@sha256:abc\nFROM scratch\nFROM alpine:$LATER\n"),
		".github/workflows/test.yaml": file("steps:\n  - uses: actions/checkout@v4\n  - uses: ./local\n" +
			"  - uses: docker/build-push-action@0123456789012345678901234567890123456789 # v6.1.0\n" +
			"  - name: x\n    uses: github/codeql-action/init@v3\n"),
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []Dependency{
		{Action, "github.com/actions/checkout", "v4"},
		{Action, "github.com/docker/build-push-action", "v6.1.0"},
		{Action, "github.com/github/codeql-action", "v3"},
		{Image, "golang", "1.27.5-bookworm"},
		{Image, "registry.home:5000/base", ""},
	}
	if !slices.Equal(found, want) {
		t.Errorf("found = %v, want %v", found, want)
	}
	if !slices.Equal(problems, []string{"Dockerfile: alpine:$LATER is set only at the build"}) {
		t.Errorf("problems = %q", problems)
	}
}
