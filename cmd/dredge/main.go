package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	_ "time/tzdata" // The schedule follows TZ also in an image without zone files.

	"github.com/Miklakapi/dredge/internal/checkout"
	"github.com/Miklakapi/dredge/internal/cli"
	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/docker"
	"github.com/Miklakapi/dredge/internal/icons"
	"github.com/Miklakapi/dredge/internal/influx"
	"github.com/Miklakapi/dredge/internal/job"
	"github.com/Miklakapi/dredge/internal/registry"
	"github.com/Miklakapi/dredge/internal/releases"
	"github.com/Miklakapi/dredge/internal/remote"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
	"github.com/Miklakapi/dredge/internal/version"
	"github.com/Miklakapi/dredge/internal/web"
	"github.com/Miklakapi/lokislog"
	"github.com/Miklakapi/weblogin"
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

	os.Exit(start(flags))
}

// start serves and scans until it is stopped, and returns the exit code.
func start(flags cli.CLI) int {
	logs := setupLogging(flags.ConfigPath)
	defer logs.close()

	cfg, err := config.Load(flags.ConfigPath)
	if err != nil {
		slog.Error("startup failed", "error", err)
		return exitError
	}

	if flags.ResetPassword || flags.DisableTOTP {
		if err := recoverLogin(cfg.Database, flags); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitError
		}
		return 0
	}

	if err := run(cfg, logs.deliver); err != nil {
		slog.Error("run failed", "error", err)
		return exitError
	}

	return 0
}

func run(cfg config.Config, deliver func(slog.Record) error) error {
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

	key, err := db.SSHKey()
	if err != nil {
		return err
	}

	daily := job.Job{
		Servers:     remote.New(key),
		Copies:      checkout.Copies{Dir: filepath.Join(filepath.Dir(cfg.Database), "repositories")},
		Docker:      docker.New(cfg.DockerSocket),
		Scanner:     scanner.New(cfg.DockerSocket),
		Store:       db,
		Registry:    registry.New(),
		Releases:    releases.New(),
		MinSeverity: cfg.Alert.MinSeverity,
		Deliver:     deliver,
	}

	if cfg.InfluxDB != nil {
		history, err := influx.New(*cfg.InfluxDB)
		if err != nil {
			return err
		}
		daily.History = history
	}

	schedule := job.NewSchedule()

	urgent := func(r store.Record) bool { return job.Urgent(r, cfg.Alert.MinSeverity) }

	// The icons are kept next to the database, in the same volume.
	cache := icons.New(filepath.Join(filepath.Dir(cfg.Database), "icons"))
	daily.Icons = cache

	handler, err := web.New(cfg.Web, db, urgent, schedule, cache)
	if err != nil {
		return err
	}

	server, err := serve(cfg.Web.Listen, handler)
	if err != nil {
		return err
	}
	defer server.Close()

	slog.Info("started", "version", version.VersionString(), "schedule", cfg.Schedule)

	return schedule.Daily(ctx, cfg.Schedule, lastScan.Finished, daily.Run)
}

// recoverLogin takes away what keeps the owner from logging in, as the flags ask.
func recoverLogin(database string, flags cli.CLI) error {
	db, err := store.Open(database)
	if err != nil {
		return err
	}
	defer db.Close()

	if flags.ResetPassword {
		if err := db.ResetPassword(); err != nil {
			return err
		}
		fmt.Println("There is no password now. Open dredge to set a new one.")
	}

	if flags.DisableTOTP {
		if err := disableTOTP(db); err != nil {
			return err
		}
		fmt.Println("dredge asks for no code at login now.")
	}

	return nil
}

func disableTOTP(db store.Store) error {
	logins, err := weblogin.NewSQLite(db.DB())
	if err != nil {
		return err
	}

	return logins.DeleteTOTP(context.Background(), web.Owner)
}

// serve listens at once, so a taken port stops the start, and answers in the background.
func serve(address string, handler http.Handler) (*http.Server, error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}

	// Requests are tiny, a slow one is not allowed to hold a connection.
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("web page stopped", "error", err)
		}
	}()

	return server, nil
}

// Records go to the container log, and to Loki when it is set up.
type logging struct {
	console slog.Handler
	loki    *lokislog.Handler // Nil when there is no Loki.
}

func setupLogging(configPath string) logging {
	logs := logging{console: slog.NewTextHandler(os.Stderr, nil)}
	handlers := []slog.Handler{logs.console}

	var lokiErr error
	if log := config.Log(configPath); log.Loki != nil {
		var level slog.Level
		_ = level.UnmarshalText([]byte(log.Level)) // Log returns only known levels.

		logs.loki, lokiErr = lokislog.New(*log.Loki, "dredge", level)
		if lokiErr == nil {
			handlers = append(handlers, logs.loki)
		}
	}

	slog.SetDefault(slog.New(slog.NewMultiHandler(handlers...)))

	if lokiErr != nil {
		slog.Error("logs are not sent to Loki", "error", lokiErr)
	}

	return logs
}

// deliver logs the record and, unlike slog, tells whether Loki took it.
func (l logging) deliver(record slog.Record) error {
	ctx := context.Background()
	err := l.console.Handle(ctx, record)

	if l.loki == nil || !l.loki.Enabled(ctx, record.Level) {
		return err
	}

	return l.loki.Send(ctx, record)
}

// close sends the logs that still wait for Loki.
func (l logging) close() {
	if l.loki != nil {
		l.loki.Close()
	}
}

func printErrorAndExit(err error, code int) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(code)
}
