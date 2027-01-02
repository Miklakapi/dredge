package dependencies

import (
	"testing"
	"testing/fstest"
)

func TestLockFromAboveHasToTakeTheProject(t *testing.T) {
	file := func(content string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(content)} }
	files := fstest.MapFS{
		"package.json":              file(`{"workspaces": {"packages": ["./packages/*"]}}`),
		"yarn.lock":                 file(""),
		"packages/app/package.json": file("{}"),
		"tool/package.json":         file("{}"),
	}

	for dir, want := range map[string]bool{".": true, "packages/app": true, "tool": false} {
		if locked, err := NodeLocked(files, dir); err != nil || locked != want {
			t.Errorf("%s locked = %v, error = %v, want %v", dir, locked, err, want)
		}
	}
}

func TestPnpmLockAboutItselfFirst(t *testing.T) {
	file := func(content string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(content)} }

	found, _, err := Direct(fstest.MapFS{
		"package.json":   file(`{"dependencies": {"vue": "^3"}}`),
		"pnpm-lock.yaml": file("---\nimporters:\n  .:\n    packageManagerDependencies:\n      pnpm:\n        version: 11.0.0\n---\nimporters:\n  .:\n    dependencies:\n      vue:\n        version: 3.4.1\n"),
	})
	if err != nil || len(found) != 1 || found[0].Version != "3.4.1" {
		t.Errorf("found = %v, error = %v", found, err)
	}
}

func TestYAMLWithAKeyTwiceIsBroken(t *testing.T) {
	for _, content := range []string{"a: 1\na: 2\n", "a: 1\n---\nb: 1\nb: 2\n"} {
		if _, err := YAMLDocuments([]byte(content)); err == nil {
			t.Errorf("taken: %q", content)
		}
	}
}
