package job

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/influx"
	"github.com/Miklakapi/dredge/internal/store"
)

type fakeHistory struct{ counts []influx.Counts }

func (f *fakeHistory) Write(_ context.Context, counts []influx.Counts, _ time.Time) error {
	f.counts = counts
	return nil
}

func TestHistoryCountsRunningApps(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "dredge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now()
	save := func(app string, seen time.Time, failed bool, found ...store.Found) {
		t.Helper()
		if err := db.SaveImages(app, []store.Image{{Name: app + ":1", Packages: 1, Failed: failed}}, seen); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Save(app, found, seen); err != nil {
			t.Fatal(err)
		}
	}
	finding := func(cve, pkg, severity, fixedIn string, exploited bool) store.Found {
		found := record("", cve, severity, fixedIn, exploited).Found
		found.Package = pkg
		return found
	}

	save("loki", now, true,
		finding("CVE-1", "curl", "high", "", false),
		finding("CVE-1", "libcurl", "high", "1.2", false), // The same CVE.
		finding("CVE-2", "zlib", "low", "", true),
		finding("CVE-3", "zlib", "critical", "1.2", false))
	save("clean", now, false)
	save("removed", now.Add(-time.Hour), false, finding("CVE-1", "curl", "high", "1.2", false))
	save("server:off", now.Add(-time.Hour), false, finding("CVE-1", "curl", "low", "", false))

	if err := db.Ignore(store.Ignore{Reason: "not used"}, store.Vulnerability{App: "loki", CVE: "CVE-3"}); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordScan(store.Scan{AppsChecked: now, Finished: now}); err != nil {
		t.Fatal(err)
	}

	history := &fakeHistory{}
	Job{Store: db, History: history, MinSeverity: "high"}.saveHistory(t.Context(), now)

	want := []influx.Counts{
		{App: "clean"},
		{App: "loki", Total: 2, Fixable: 1, Urgent: 2, Exploited: 1, Ignored: 1, FailedImages: 1},
		{App: "server:off", Total: 1},
	}
	if !slices.Equal(history.counts, want) {
		t.Errorf("counts = %+v", history.counts)
	}
}
