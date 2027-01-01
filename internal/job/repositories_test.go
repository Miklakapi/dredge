package job

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

type fakeCopies struct {
	dir string
	err error
}

func (f *fakeCopies) Update(context.Context, string, string, string) (string, error) {
	return f.dir, f.err
}

func (f *fakeCopies) KeepOnly([]string) error { return nil }

func TestRepositoryKeepsFindingsWhenNotDownloaded(t *testing.T) {
	scannersWithOneFinding(t)
	db := storeWithServer(t)
	if err := db.AddRepository(store.Repository{Name: "lumen", URL: "https://github.com/me/lumen"}); err != nil {
		t.Fatal(err)
	}
	copies := &fakeCopies{dir: t.TempDir()}
	j := Job{Scanner: scanner.New(""), Store: db, Copies: copies}

	for _, copies.err = range []error{nil, errors.New("offline")} {
		if err := j.checkRepositories(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := db.Prune(time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}

		records, err := db.Findings(time.Now())
		if err != nil || len(records) != 1 || records[0].App != "repo:lumen" {
			t.Fatalf("download error %v: findings = %+v, %v", copies.err, records, err)
		}
	}

	if images, err := db.Images(); err != nil || images[0].Problem() != "not scanned" {
		t.Errorf("images = %+v, %v", images, err)
	}
	if err := db.RemoveRepository("lumen"); err != nil {
		t.Fatal(err)
	}
	if records, err := db.Findings(time.Now()); err != nil || len(records) != 0 {
		t.Errorf("after removal: %+v, %v", records, err)
	}
}
