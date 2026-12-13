package main

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/Miklakapi/dredge/internal/cli"
	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/docker"
	"github.com/Miklakapi/dredge/internal/logsink"
	"github.com/Miklakapi/dredge/internal/scanner"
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
	containers, err := docker.New(cfg.DockerSocket).RunningContainers()
	if err != nil {
		return err
	}

	scan := scanner.New(cfg.DockerSocket)

	for _, image := range docker.Images(containers) {
		log := slog.With("apps", strings.Join(image.Apps, ","), "image", image.Name)

		report, err := scan.Scan(image.ID)
		if err != nil {
			log.Error("scan failed", "error", err)
			continue
		}

		log.Info("image scanned", "packages", report.Packages, "findings", len(report.Findings))
	}

	return nil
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
