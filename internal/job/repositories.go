package job

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

// A download that takes longer is stuck.
const downloadTimeout = 10 * time.Minute

// Copies keeps the code of the repositories on disk.
type Copies interface {
	// Update returns the directory with the newest code of the repository.
	Update(ctx context.Context, name, url, token string) (string, error)
	KeepOnly(names []string) error
}

// It is not a scan of everything, so the time of the last one stays.
func (j Job) runRepository(ctx context.Context, name string) error {
	repositories, err := j.Store.Repositories()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(repositories, func(repository store.Repository) bool { return repository.Name == name })
	if i < 0 {
		return nil // Removed in the meantime.
	}

	if err := j.updateDatabase(ctx); err != nil {
		return err
	}
	if err := j.checkRepository(ctx, repositories[i]); err != nil {
		return err
	}
	if err := j.alert(time.Now()); err != nil {
		return err
	}
	j.saveHistory(ctx, time.Now())

	return nil
}

// One at a time, like the rest of the matching.
func (j Job) checkRepositories(ctx context.Context) error {
	if j.Copies == nil {
		return nil
	}

	repositories, err := j.Store.Repositories()
	if err != nil {
		return err
	}

	var names []string
	for _, repository := range repositories {
		names = append(names, repository.Name)
	}
	if err := j.Copies.KeepOnly(names); err != nil {
		slog.Warn("copies of removed repositories not deleted", "error", err)
	}

	for _, repository := range repositories {
		if err := j.checkRepository(ctx, repository); err != nil {
			return err
		}
	}

	return nil
}

// A repository which cannot be scanned keeps its findings.
func (j Job) checkRepository(ctx context.Context, repository store.Repository) error {
	log := slog.With("repository", repository.Name)

	report, err := j.scanRepository(ctx, repository)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if listed, listErr := j.stillListed(repository); listErr != nil || !listed {
		return listErr
	}

	if err != nil {
		log.Error("repository not scanned", "error", err)
	} else {
		log.Info("repository scanned", "packages", report.Packages, "findings", len(report.Findings))
	}

	image := store.Image{
		Name:      repository.Name,
		Packages:  report.Packages,
		Unchecked: strings.Join(report.Unchecked, ", "),
		Failed:    err != nil,
	}
	var found []store.Found
	for _, finding := range report.Findings {
		found = append(found, store.Found{Finding: finding, Image: repository.Name})
	}

	return j.save(
		map[string][]store.Found{repository.App(): found},
		map[string][]store.Image{repository.App(): {image}},
		time.Now())
}

func (j Job) scanRepository(ctx context.Context, repository store.Repository) (scanner.Report, error) {
	dir, err := j.download(ctx, repository)
	if err != nil {
		return scanner.Report{}, err
	}

	return j.Scanner.ScanRepository(ctx, dir)
}

// download brings the copy of the repository up to date and returns where it is.
func (j Job) download(ctx context.Context, repository store.Repository) (string, error) {
	token, err := j.Store.GitToken(repository.URL)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	return j.Copies.Update(ctx, repository.Name, repository.URL, token)
}

// stillListed is false for a repository which was removed or replaced while it was scanned.
func (j Job) stillListed(repository store.Repository) (bool, error) {
	repositories, err := j.Store.Repositories()

	return slices.Contains(repositories, repository), err
}
