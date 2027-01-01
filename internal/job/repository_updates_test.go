package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Miklakapi/dredge/internal/store"
)

type fakeReleases struct{ err error }

func (f *fakeReleases) Go(context.Context, string) ([]string, error) {
	return []string{"v1.2.0", "v1.2.3", "v1.5.0", "v2.0.0"}, f.err
}

func (f *fakeReleases) Npm(context.Context, string) ([]string, error)       { return nil, f.err }
func (f *fakeReleases) Pypi(context.Context, string) ([]string, error)      { return nil, f.err }
func (f *fakeReleases) Packagist(context.Context, string) ([]string, error) { return nil, f.err }
func (f *fakeReleases) GoItself(context.Context) ([]string, error)          { return nil, f.err }

func TestRepositoryUpdatesStayWhileTheRegistryIsDown(t *testing.T) {
	db := storeWithServer(t)
	if err := db.AddRepository(store.Repository{Name: "lumen", URL: "https://github.com/me/lumen"}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	goMod := "module a\n\nrequire example.com/lib v1.2.0\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatal(err)
	}
	releases := &fakeReleases{}
	j := Job{Store: db, Copies: &fakeCopies{dir: dir}, Releases: releases}

	for _, releases.err = range []error{nil, errors.New("offline")} {
		if err := j.runRepositoryUpdates(t.Context(), ""); err != nil {
			t.Fatal(err)
		}

		all, err := db.AllRepositoryUpdates()
		if err != nil || len(all["lumen"].Packages) != 1 {
			t.Fatalf("%v: updates = %+v, %v", releases.err, all, err)
		}
		got := all["lumen"].Packages[0]
		if got.Patch != "v1.2.3" || got.Minor != "v1.5.0" || got.Major != "v2.0.0" {
			t.Errorf("newer = %+v", got)
		}
	}

	if all, _ := db.AllRepositoryUpdates(); all["lumen"].Problem != "example.com/lib: offline" {
		t.Errorf("problem = %q", all["lumen"].Problem)
	}
}

func TestWithoutMajor(t *testing.T) {
	for module, want := range map[string]string{
		"git.home/me/lib":     "git.home/me/lib",
		"git.home/me/lib/v2":  "git.home/me/lib",
		"git.home/me/vendors": "git.home/me/vendors",
	} {
		if got := withoutMajor(module); got != want {
			t.Errorf("%s: %s", module, got)
		}
	}
}
