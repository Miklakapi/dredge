package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // The schedule follows TZ also in an image without zone files.

	"github.com/Miklakapi/dredge/internal/cli"
	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/docker"
	"github.com/Miklakapi/dredge/internal/job"
	"github.com/Miklakapi/dredge/internal/logsink"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
	"github.com/Miklakapi/dredge/internal/version"
)

const (
	exitError = 1
	exitUsage = 2
)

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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()

	lastScan, err := db.LastScan()
	if err != nil {
		return err
	}

	daily := job.Job{
		Docker:      docker.New(cfg.DockerSocket),
		Scanner:     scanner.New(cfg.DockerSocket),
		Store:       db,
		MinSeverity: cfg.Alert.MinSeverity,
	}

	slog.Info("started", "version", version.VersionString(), "schedule", cfg.Schedule)

	return job.Daily(ctx, cfg.Schedule, lastScan.Finished, daily.Run)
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
