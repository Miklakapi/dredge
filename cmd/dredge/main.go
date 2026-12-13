package main

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/cli"
	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/docker"
	"github.com/Miklakapi/dredge/internal/logsink"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
	"github.com/Miklakapi/dredge/internal/version"
)

const (
	exitError = 1
	exitUsage = 2
)

// Apps that have not been scanned for this long are removed from the database.
const forgetAfter = 30 * 24 * time.Hour

func main() {
	flags, err := cli.ParseFlags()
	if err != nil {
		printErrorAndExit(err, exitUsage)
	}

	if flags.Version {
		fmt.Println(version.VersionString())
		return
	}

	setupLogging(flags.ConfigPath)

	cfg, err := config.Load(flags.ConfigPath)
	if err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(exitError)
	}

	if err := run(cfg); err != nil {
		slog.Error("run failed", "error", err)
		os.Exit(exitError)
	}
}

func run(cfg config.Config) error {
	db, err := store.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()

	containers, err := docker.New(cfg.DockerSocket).RunningContainers()
	if err != nil {
		return err
	}

	found, failed := scanImages(scanner.New(cfg.DockerSocket), docker.Images(containers))

	return save(db, found, failed)
}

// scanImages returns the findings of every app, and the apps with an image that was not scanned.
func scanImages(scan scanner.Scanner, images []docker.Image) (map[string][]store.Found, map[string]bool) {
	found := map[string][]store.Found{}
	failed := map[string]bool{}

	for _, image := range images {
		log := slog.With("apps", strings.Join(image.Apps, ","), "image", image.Name)

		report, err := scan.Scan(image.ID)
		if err != nil {
			log.Error("scan failed", "error", err)
		} else {
			log.Info("image scanned", "packages", report.Packages, "findings", len(report.Findings))
		}

		for _, app := range image.Apps {
			failed[app] = failed[app] || err != nil
			for _, finding := range report.Findings {
				found[app] = append(found[app], store.Found{Finding: finding, Image: image.Name})
			}
		}
	}

	return found, failed
}

// An app with a failed image keeps its previous findings, a partial result would look like a fix.
func save(db store.Store, found map[string][]store.Found, failed map[string]bool) error {
	now := time.Now()

	for app, broken := range failed {
		if broken {
			continue
		}

		added, err := db.Save(app, found[app], now)
		if err != nil {
			return err
		}
		slog.Info("app checked", "app", app, "new", added)
	}

	return db.Prune(now.Add(-forgetAfter))
}

func setupLogging(configPath string) {
	handlers := []slog.Handler{slog.NewTextHandler(os.Stderr, nil)}

	var lokiErr error
	if log := config.Log(configPath); log.Loki != nil {
		host, _ := os.Hostname()

		loki, err := logsink.NewLoki(*log.Loki, log.Level, host)
		if err == nil {
			handlers = append(handlers, loki)
		}
		lokiErr = err
	}

	slog.SetDefault(slog.New(slog.NewMultiHandler(handlers...)))

	if lokiErr != nil {
		slog.Error("logs are not sent to Loki", "error", lokiErr)
	}
}

func printErrorAndExit(err error, code int) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(code)
}
