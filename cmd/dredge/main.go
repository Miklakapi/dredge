package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/Miklakapi/dredge/internal/cli"
	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/logsink"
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

	slog.Info("configuration loaded", "schedule", cfg.Schedule, "min_severity", cfg.Alert.MinSeverity)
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
