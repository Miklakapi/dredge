package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/probe"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/tags"
)

var (
	monday  = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	tuesday = monday.Add(24 * time.Hour)
)

func open(t *testing.T) Store {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "dredge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func found(cve, fixedIn string) Found {
	return Found{Image: "nginx:1", Finding: scanner.Finding{ID: cve, Package: "nginx", FixedIn: fixedIn}}
}

func save(t *testing.T, db Store, now time.Time, list ...Found) int {
	t.Helper()
	added, err := db.Save("proxy", list, now)
	if err != nil {
		t.Fatal(err)
	}
	return added
}

func records(t *testing.T, db Store, now time.Time) []Record {
	t.Helper()
	list, err := db.Findings(now)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func ignore(t *testing.T, db Store, cve string, rule Ignore) {
	t.Helper()
	if err := db.Ignore(rule, Vulnerability{App: "proxy", CVE: cve}); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyUnknownFindingsAreNew(t *testing.T) {
	db := open(t)

	if added := save(t, db, monday, found("CVE-1", "")); added != 1 {
		t.Fatalf("first scan added %d", added)
	}
	if added := save(t, db, tuesday, found("CVE-1", ""), found("CVE-2", "")); added != 1 {
		t.Fatalf("second scan added %d", added)
	}

	list := records(t, db, tuesday)
	if len(list) != 2 || !list[0].FirstSeen.Equal(monday) || !list[1].FirstSeen.Equal(tuesday) {
		t.Errorf("records = %+v", list)
	}
}

func TestImagesSharingAPackage(t *testing.T) {
	db := open(t)

	if added := save(t, db, monday, found("CVE-1", "1.2"), found("CVE-1", "")); added != 1 {
		t.Errorf("added = %d", added)
	}
	if list := records(t, db, monday); len(list) != 1 || list[0].FixedIn != "1.2" {
		t.Errorf("records = %+v", list)
	}
}

func TestEveryVersionOfAPackageIsKept(t *testing.T) {
	db := open(t)

	list := []Found{found("CVE-1", ""), found("CVE-1", ""), found("CVE-1", "")}
	list[0].Version, list[1].Version, list[2].Version = "6.2.0", "7.0.0", "6.2.0"
	save(t, db, monday, list...)

	if version := records(t, db, monday)[0].Version; version != "6.2.0, 7.0.0" {
		t.Errorf("version = %q", version)
	}
}

func TestIgnoreEnds(t *testing.T) {
	db := open(t)
	save(t, db, monday, found("CVE-1", ""), found("CVE-2", ""))
	ignore(t, db, "CVE-1", Ignore{Reason: "not used", Until: tuesday})
	ignore(t, db, "CVE-2", Ignore{Reason: "waiting", UntilFix: true})

	list := records(t, db, monday)
	if list[0].Ignored == nil || !list[0].Ignored.Until.Equal(tuesday) || list[1].Ignored == nil {
		t.Fatalf("records = %+v", list)
	}

	save(t, db, tuesday, found("CVE-1", ""), found("CVE-2", "2.0"))

	for _, record := range records(t, db, tuesday) {
		if record.Ignored != nil {
			t.Errorf("%s is still ignored: %+v", record.ID, record.Ignored)
		}
	}
}

func TestIgnoreIsForgottenWithItsCVE(t *testing.T) {
	db := open(t)
	save(t, db, monday, found("CVE-1", ""))
	ignore(t, db, "CVE-1", Ignore{Reason: "not used"})

	save(t, db, tuesday)
	save(t, db, tuesday, found("CVE-1", ""))

	if list := records(t, db, tuesday); list[0].Ignored != nil {
		t.Errorf("the old ignore came back: %+v", list[0].Ignored)
	}
}

func TestAlertedUntilIgnored(t *testing.T) {
	db := open(t)
	save(t, db, monday, found("CVE-1", ""))
	if err := db.MarkAlerted(records(t, db, monday)); err != nil {
		t.Fatal(err)
	}

	save(t, db, tuesday, found("CVE-1", ""))
	if !records(t, db, tuesday)[0].Alerted {
		t.Fatal("the next scan forgot the alert")
	}

	ignore(t, db, "CVE-1", Ignore{Reason: "later", Until: tuesday})
	if records(t, db, tuesday)[0].Alerted {
		t.Error("it would stay silent after the ignore ends")
	}
}

func TestSeenSurvivesScans(t *testing.T) {
	db := open(t)
	save(t, db, monday, found("CVE-1", ""))
	if err := db.MarkSeen(records(t, db, monday)); err != nil {
		t.Fatal(err)
	}

	save(t, db, tuesday, found("CVE-1", ""), found("CVE-2", ""))

	list := records(t, db, tuesday)
	if !list[0].Seen || list[1].Seen {
		t.Errorf("records = %+v", list)
	}
}

func TestImagesOfAnApp(t *testing.T) {
	db := open(t)
	saveImages := func(app string, now time.Time, images ...Image) {
		t.Helper()
		if err := db.SaveImages(app, images, now); err != nil {
			t.Fatal(err)
		}
	}

	saveImages("proxy", monday, Image{Name: "nginx:1", Packages: 5})
	saveImages("gone", monday, Image{Name: "old:1"})
	saveImages("proxy", tuesday, Image{Name: "nginx:2", Packages: 6}, Image{Name: "nginx:2", Failed: true})

	images, err := db.Images()
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 2 || images[0].App != "gone" || images[1].Name != "nginx:2" || !images[1].Failed {
		t.Fatalf("images = %+v", images)
	}

	if err := db.Prune(tuesday); err != nil {
		t.Fatal(err)
	}
	if images, err := db.Images(); err != nil || len(images) != 1 || images[0].App != "proxy" {
		t.Errorf("after prune: %+v, %v", images, err)
	}
}

func TestVersionsReplaceTheOldOnes(t *testing.T) {
	db := open(t)
	first := Versions{
		Image:   "a:1",
		Newer:   tags.Newer{Patch: "1.1", Major: "2.0"},
		Source:  "https://github.com/x/y",
		Version: "1.0",
		Checked: monday,
	}
	if err := db.SaveVersions([]Versions{first, {Image: "b:1", Problem: "no version"}}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveVersions([]Versions{first}); err != nil {
		t.Fatal(err)
	}

	all, err := db.AllVersions()
	if err != nil || len(all) != 1 {
		t.Fatalf("versions = %+v, %v", all, err)
	}
	if got := all["a:1"]; got.Newer != first.Newer || got.Source != first.Source || got.Version != first.Version || !got.Checked.Equal(monday) {
		t.Errorf("versions = %+v", got)
	}
}

func TestServerUpdatesReplaceTheOldOnes(t *testing.T) {
	db := open(t)
	first := ServerUpdates{
		Server:   "pi",
		Probe:    "v1.2.0",
		Packages: []probe.Upgrade{{Name: "tzdata", From: "1", To: "2"}, {Name: "libssl3", From: "3", To: "4", Security: true}},
		Checked:  monday,
	}
	if err := db.SaveServerUpdates([]ServerUpdates{first, {Server: "gone", Problem: "unreachable"}}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveServerUpdates([]ServerUpdates{first, {Server: "off", Problem: "unreachable"}}); err != nil {
		t.Fatal(err)
	}

	all, err := db.AllServerUpdates()
	if err != nil || len(all) != 2 {
		t.Fatalf("updates = %+v, %v", all, err)
	}
	if got := all["pi"]; !slices.Equal(got.Packages, first.Packages) || got.Probe != "v1.2.0" || !got.Checked.Equal(monday) || got.Security() != 1 {
		t.Errorf("updates = %+v", got)
	}
	if got := all["off"]; got.Problem != "unreachable" || got.Packages == nil || !got.Checked.IsZero() {
		t.Errorf("never answered = %+v", got)
	}
}

func TestPackageInTwoImages(t *testing.T) {
	db := open(t)
	found := []Found{
		{Finding: scanner.Finding{ID: "CVE-1", Package: "tar", Severity: "low", Version: "6.2", FixedIn: "9.0"}, Image: "a:1"},
		{Finding: scanner.Finding{ID: "CVE-1", Package: "tar", Severity: "high", Version: "7.0", FixedIn: "10.3"}, Image: "b:1"},
		{Finding: scanner.Finding{ID: "CVE-1", Package: "tar", Severity: "low", Version: "6.2"}, Image: "a:1"},
	}
	if added, err := db.Save("proxy", found, monday); err != nil || added != 1 {
		t.Fatalf("added = %d, %v", added, err)
	}

	records, err := db.Findings(monday)
	if err != nil || len(records) != 1 {
		t.Fatalf("records = %+v, %v", records, err)
	}
	r := records[0]
	if r.Image != "a:1, b:1" || r.Version != "6.2, 7.0" || r.FixedIn != "9.0, 10.3" || r.Severity != "high" {
		t.Errorf("row = %+v", r)
	}
}

func TestLastScan(t *testing.T) {
	db := open(t)

	if scan, err := db.LastScan(); err != nil || !scan.Finished.IsZero() {
		t.Fatalf("scan = %+v, %v", scan, err)
	}

	for _, want := range []Scan{{AppsChecked: monday, Finished: monday, Images: 3}, {AppsChecked: monday, Finished: tuesday, Images: 4, Failed: 1}} {
		if err := db.RecordScan(want); err != nil {
			t.Fatal(err)
		}
		scan, err := db.LastScan()
		if err != nil || !scan.AppsChecked.Equal(want.AppsChecked) || !scan.Finished.Equal(want.Finished) || scan.Images != want.Images || scan.Failed != want.Failed {
			t.Errorf("scan = %+v, %v", scan, err)
		}
	}
}

func TestPrune(t *testing.T) {
	db := open(t)
	save(t, db, monday, found("CVE-1", ""))

	if err := db.Prune(monday); err != nil {
		t.Fatal(err)
	}
	if len(records(t, db, monday)) != 1 {
		t.Fatal("a recently scanned app was pruned")
	}

	if err := db.Prune(tuesday); err != nil {
		t.Fatal(err)
	}
	if len(records(t, db, tuesday)) != 0 {
		t.Error("an app that is gone was kept")
	}
}

func TestSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dredge.db")

	for _, want := range []int{1, 0} {
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if added := save(t, db, monday, found("CVE-1", "")); added != want {
			t.Errorf("added = %d, want %d", added, want)
		}
		db.Close()
	}
}

func TestThePasswordIsSetOnce(t *testing.T) {
	db := open(t)

	if err := db.SetUpPassword([]byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := db.SetUpPassword([]byte("second")); !errors.Is(err, ErrPasswordSet) {
		t.Errorf("second SetUpPassword() = %v", err)
	}
	if hash, err := db.PasswordHash(); err != nil || string(hash) != "first" {
		t.Errorf("PasswordHash() = %q, %v", hash, err)
	}

	if err := db.ResetPassword(); err != nil {
		t.Fatal(err)
	}
	if err := db.SetUpPassword([]byte("third")); err != nil {
		t.Errorf("SetUpPassword() after a reset = %v", err)
	}
}

func TestOnlyTheOwnerReadsTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dredge.db")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	for _, file := range []string{path, path + "-wal"} {
		info, err := os.Stat(file)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v", file, info.Mode().Perm(), err)
		}
	}
}
