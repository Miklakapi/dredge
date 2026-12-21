package job

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

func record(app, cve, severity, fixedIn string, exploited bool) store.Record {
	return store.Record{App: app, Found: store.Found{Finding: scanner.Finding{
		ID: cve, Severity: severity, FixedIn: fixedIn, Exploited: exploited,
	}}}
}

func TestUrgent(t *testing.T) {
	tests := []struct {
		severity, fixedIn string
		exploited         bool
		want              bool
	}{
		{"critical", "1.2", false, true},
		{"high", "1.2", false, true},
		{"critical", "", false, false},
		{"medium", "1.2", false, false},
		{"unknown", "1.2", false, false},
		{"negligible", "", true, true},
	}

	for _, test := range tests {
		if got := Urgent(record("a", "CVE-1", test.severity, test.fixedIn, test.exploited), "high"); got != test.want {
			t.Errorf("%+v: urgent = %v", test, got)
		}
	}
}

func TestSummaryCountsACVEOfAnAppOnce(t *testing.T) {
	total, exploited, apps := summarize([]store.Record{
		record("loki", "CVE-1", "high", "1.2", false),
		record("loki", "CVE-1", "high", "1.2", true),
		record("immich", "CVE-1", "high", "1.2", false),
	})

	if total != 2 || exploited != 1 || !slices.Equal(apps, []string{"immich", "loki"}) {
		t.Errorf("summary = %d, %d, %v", total, exploited, apps)
	}
}

func TestAlertRepeatsUntilDelivered(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "dredge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	finding := record("loki", "CVE-1", "high", "1.2", false).Found
	if _, err := db.Save("loki", []store.Found{finding}, time.Now()); err != nil {
		t.Fatal(err)
	}

	var down bool
	delivered := 0
	daily := Job{Store: db, MinSeverity: "high", Deliver: func(slog.Record) error {
		if down {
			return errors.New("unreachable")
		}
		delivered++
		return nil
	}}

	for _, down = range []bool{true, false, false} {
		if err := daily.alert(time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	if delivered != 1 {
		t.Errorf("delivered %d times, want once", delivered)
	}
}

func TestFailedImageKeepsOldFindings(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "dredge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	old := map[string][]store.Found{"loki": {record("loki", "CVE-1", "high", "", false).Found}}
	fresh := map[string][]store.Found{"loki": {record("loki", "CVE-2", "high", "", false).Found}}
	for _, failed := range []bool{false, true} {
		found := old
		if failed {
			found = fresh
		}
		scanned := map[string][]store.Image{"loki": {{Name: "loki:3", Failed: failed}}}
		if err := (Job{Store: db}).save(found, scanned, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	records, err := db.Findings(time.Now())
	if err != nil || len(records) != 2 {
		t.Errorf("findings = %+v, %v", records, err)
	}
	if images, err := db.Images(); err != nil || len(images) != 1 || !images[0].Failed {
		t.Errorf("images = %+v, %v", images, err)
	}
}

func TestAskedRunHappensOnce(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	schedule := NewSchedule()
	schedule.RunVulnerabilities()
	schedule.RunUpdates()

	var runs []Request
	err := schedule.Daily(ctx, "12:00", time.Now(), func(_ context.Context, request Request) {
		runs = append(runs, request)
		schedule.RunServer("pi") // Ignored, a run is going.
		stop()
	})

	if err != nil || !slices.Equal(runs, []Request{{Part: Vulnerabilities}}) || schedule.Scanning() || schedule.Checking() {
		t.Errorf("runs = %+v, %v", runs, err)
	}
}

func TestEachButtonShowsItsOwnRun(t *testing.T) {
	tests := []struct {
		ask                func(*Schedule)
		scanning, checking bool
	}{
		{(*Schedule).RunVulnerabilities, true, false},
		{(*Schedule).RunUpdates, false, true},
		{func(s *Schedule) { s.RunServer("pi") }, true, false},
		{func(s *Schedule) { s.RunServerUpdates("pi") }, false, true},
		{func(s *Schedule) { s.running.Store(int32(Everything) + 1) }, true, true}, // The daily run.
		{func(*Schedule) {}, false, false},
	}

	for _, test := range tests {
		schedule := NewSchedule()
		test.ask(schedule)

		if schedule.Scanning() != test.scanning || schedule.Checking() != test.checking {
			t.Errorf("scanning = %v, checking = %v; want %v, %v",
				schedule.Scanning(), schedule.Checking(), test.scanning, test.checking)
		}
	}
}

func TestNextRun(t *testing.T) {
	warsaw, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Fatal(err)
	}
	noon := time.Date(0, 1, 1, 12, 0, 0, 0, time.UTC)
	at := func(month time.Month, day, hour int) time.Time {
		return time.Date(2026, month, day, hour, 0, 0, 0, warsaw)
	}

	tests := []struct{ now, want time.Time }{
		{at(12, 13, 11), at(12, 13, 12)},
		{at(12, 13, 12), at(12, 14, 12)},
		{at(10, 24, 13), at(10, 25, 12)}, // The clocks go back that night.
	}

	for _, test := range tests {
		if got := nextRun(test.now, noon); !got.Equal(test.want) {
			t.Errorf("after %s: %s, want %s", test.now, got, test.want)
		}
	}
}
