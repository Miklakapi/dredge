package job

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/Miklakapi/dredge/internal/influx"
	"github.com/Miklakapi/dredge/internal/store"
)

// History keeps how many vulnerabilities there were.
type History interface {
	Write(ctx context.Context, counts []influx.Counts, at time.Time) error
}

// saveHistory writes the counts of every running app and server, also after a scan of one,
// so their sum is always complete. The scan is worth keeping without them.
func (j Job) saveHistory(ctx context.Context, now time.Time) {
	if j.History == nil {
		return
	}

	counts, err := j.counts(now)
	if err == nil {
		err = j.History.Write(ctx, counts, now)
	}
	if err != nil {
		slog.Warn("counts not saved to InfluxDB", "error", err)
	}
}

func (j Job) counts(now time.Time) ([]influx.Counts, error) {
	scan, err := j.Store.LastScan()
	if err != nil {
		return nil, err
	}
	images, err := j.Store.Images()
	if err != nil {
		return nil, err
	}
	records, err := j.Store.Findings(now)
	if err != nil {
		return nil, err
	}

	// An app without findings gets zeros, so a fix of the last one shows.
	apps := map[string]*influx.Counts{}
	gone := store.Gone(images, scan.AppsChecked)
	for _, image := range images {
		if gone[image.App] {
			continue
		}
		if apps[image.App] == nil {
			apps[image.App] = &influx.Counts{App: image.App}
		}
		if image.Failed {
			apps[image.App].FailedImages++
		}
	}

	for id, records := range byVulnerability(records) {
		if app := apps[id.App]; app != nil {
			j.add(app, records)
		}
	}

	var counts []influx.Counts
	for _, name := range slices.Sorted(maps.Keys(apps)) {
		counts = append(counts, *apps[name])
	}

	return counts, nil
}

// A CVE of an app is in one record for every package it is in.
func byVulnerability(records []store.Record) map[store.Vulnerability][]store.Record {
	grouped := map[store.Vulnerability][]store.Record{}
	for _, r := range records {
		id := store.Vulnerability{App: r.App, CVE: r.ID}
		grouped[id] = append(grouped[id], r)
	}

	return grouped
}

// add counts one CVE, given by its records.
func (j Job) add(counts *influx.Counts, records []store.Record) {
	// An ignore is for the CVE, so all records have it or none.
	if records[0].Ignored != nil {
		counts.Ignored++
		return
	}

	counts.Total++
	if slices.ContainsFunc(records, func(r store.Record) bool { return r.FixedIn != "" }) {
		counts.Fixable++
	}
	if slices.ContainsFunc(records, func(r store.Record) bool { return Urgent(r, j.MinSeverity) }) {
		counts.Urgent++
	}
	if slices.ContainsFunc(records, func(r store.Record) bool { return r.Exploited }) {
		counts.Exploited++
	}
}
