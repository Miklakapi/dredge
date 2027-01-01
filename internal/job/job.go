// Package job checks everything that runs, every server and every repository, once a day.
package job

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/docker"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

// Apps that have not been scanned for this long are removed from the database.
const forgetAfter = 30 * 24 * time.Hour

type Job struct {
	Docker      docker.Client
	Servers     Servers
	Copies      Copies // Nil when the repositories are not checked.
	Scanner     scanner.Scanner
	Store       store.Store
	MinSeverity string   // A finding with a fix alerts from this severity.
	Icons       Icons    // Nil when there is no page to show them on.
	History     History  // Nil when the counts are not kept.
	Registry    Registry // Nil when the newer versions are not looked for.
	Releases    Releases // Nil when those of the repositories are not.

	// Deliver logs a record and, unlike slog, tells whether it arrived.
	Deliver func(slog.Record) error
}

// Icons downloads the picture of an app, unless it has it already.
type Icons interface {
	Fetch(ctx context.Context, app string, images []string) error
}

// Run does what the request asks for: scans or checks for newer versions one server or repository,
// or scans every running image, server and repository for CVEs, or looks for newer versions of the images
// and of the packages of the servers, or both of the last two.
// It saves the results and alerts about the new ones.
func (j Job) Run(ctx context.Context, request Request) {
	switch {
	case request.Server != "" && request.Part == Updates:
		fail(ctx, "check for updates failed", j.runServerUpdates(ctx, request.Server))
	case request.Server != "":
		fail(ctx, "scan failed", j.runServer(ctx, request.Server))
	case request.Repository != "" && request.Part == Updates:
		fail(ctx, "check for updates failed", j.runRepositoryUpdates(ctx, request.Repository))
	case request.Repository != "":
		fail(ctx, "scan failed", j.runRepository(ctx, request.Repository))
	default:
		if request.Part != Updates {
			fail(ctx, "scan failed", j.run(ctx))
		}
		if request.Part != Vulnerabilities {
			fail(ctx, "check for updates failed", j.runUpdates(ctx))
		}
	}
}

func fail(ctx context.Context, message string, err error) {
	if err != nil && ctx.Err() == nil {
		slog.Error(message, "error", err)
	}
}

func (j Job) run(ctx context.Context) error {
	containers, err := j.Docker.RunningContainers()
	if err != nil {
		return err
	}
	images := docker.Images(containers)

	if err := j.updateDatabase(ctx); err != nil {
		return err
	}
	// Before the images, so the servers work at the same time.
	lists, stop, err := j.collectLists(ctx)
	if err != nil {
		return err
	}
	defer stop()

	found, scanned, failedImages := j.scan(ctx, images)
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// Before the save, so the page never shows an app whose icon is still on its way.
	j.fetchIcons(ctx, scanned)

	now := time.Now()
	if err := j.save(found, scanned, now); err != nil {
		return err
	}
	// After the apps, so a slow server does not hold back their results.
	if err := j.checkServers(ctx, lists); err != nil {
		return err
	}
	if err := j.checkRepositories(ctx); err != nil {
		return err
	}
	if err := j.Store.Prune(now.Add(-forgetAfter)); err != nil {
		return err
	}
	if err := j.alert(time.Now()); err != nil {
		return err
	}
	scan := store.Scan{AppsChecked: now, Finished: time.Now(), Images: len(images), Failed: failedImages}
	if err := j.Store.RecordScan(scan); err != nil {
		return err
	}

	j.saveHistory(ctx, scan.Finished)

	// Grafana alerts when this line is missing.
	slog.Info("scan finished", "images", len(images), "failed", failedImages)
	return nil
}

// Without it the scan would miss the newest ones, so it waits for the next run.
func (j Job) updateDatabase(ctx context.Context) error {
	if err := j.Scanner.UpdateDatabase(ctx); err != nil {
		return fmt.Errorf("vulnerability database not updated: %w", err)
	}

	return nil
}

// scan returns the findings and images of every app, and the number of images that failed.
func (j Job) scan(ctx context.Context, images []docker.Image) (map[string][]store.Found, map[string][]store.Image, int) {
	found := map[string][]store.Found{}
	scanned := map[string][]store.Image{}
	failed := 0

	for _, image := range images {
		log := slog.With("apps", strings.Join(image.Apps, ","), "image", image.Name)

		report, err := j.Scanner.Scan(ctx, image.ID)
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			failed++
			log.Error("image not scanned", "error", err)
		} else {
			log.Info("image scanned", "packages", report.Packages, "findings", len(report.Findings))
		}

		for _, app := range image.Apps {
			scanned[app] = append(scanned[app], store.Image{Name: image.Name, Packages: report.Packages, Failed: err != nil})
			for _, finding := range report.Findings {
				found[app] = append(found[app], store.Found{Finding: finding, Image: image.Name})
			}
		}
	}

	return found, scanned, failed
}

// Icons are only looks, so the scan goes on without them.
func (j Job) fetchIcons(ctx context.Context, scanned map[string][]store.Image) {
	if j.Icons == nil {
		return
	}

	for app, images := range scanned {
		var names []string
		for _, image := range images {
			names = append(names, image.Name)
		}

		// The next app would most likely fail the same way.
		if err := j.Icons.Fetch(ctx, app, names); err != nil {
			slog.Warn("icons not downloaded", "app", app, "error", err)
			return
		}
	}
}

// With a failed image the result is partial: it may bring new findings, but removes none.
func (j Job) save(found map[string][]store.Found, scanned map[string][]store.Image, now time.Time) error {
	for app, images := range scanned {
		if err := j.Store.SaveImages(app, images, now); err != nil {
			return err
		}
		save := j.Store.Save
		if slices.ContainsFunc(images, func(image store.Image) bool { return image.Failed }) {
			save = j.Store.Add
		}

		added, err := save(app, found[app], now)
		if err != nil {
			return err
		}
		slog.Info("app checked", "app", app, "new", added)
	}

	return nil
}
