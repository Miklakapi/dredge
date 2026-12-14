package job

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"time"

	"github.com/Miklakapi/dredge/internal/remote"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

// Servers gets the package list of a server.
type Servers interface {
	Scan(ctx context.Context, server remote.Server, list io.Writer) (string, error)
}

// It is not a scan of everything, so the time of the last one stays.
func (j Job) runServer(ctx context.Context, name string) error {
	servers, err := j.Store.Servers()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(servers, func(server store.Server) bool { return server.Name == name })
	if i < 0 {
		return nil // Removed in the meantime.
	}

	if err := j.updateDatabase(ctx); err != nil {
		return err
	}
	if err := j.scanServer(ctx, servers[i]); err != nil {
		return err
	}

	return j.alert(time.Now())
}

func (j Job) scanServers(ctx context.Context) error {
	servers, err := j.Store.Servers()
	if err != nil {
		return err
	}

	for _, server := range servers {
		if err := j.scanServer(ctx, server); err != nil {
			return err
		}
	}

	return nil
}

// A server that is off keeps its last result, that is not an error.
func (j Job) scanServer(ctx context.Context, server store.Server) error {
	log := slog.With("server", server.Name)

	report, err := j.checkServer(ctx, server)
	if ctx.Err() != nil {
		return ctx.Err()
	}

	unreachable := errors.Is(err, remote.ErrUnreachable)
	if err := j.Store.MarkUnreachable(server.Name, unreachable); err != nil {
		return err
	}

	switch {
	case unreachable:
		log.Info("server unreachable")
		return nil
	case err != nil:
		log.Error("server not scanned", "error", err)
	default:
		log.Info("server scanned", "packages", report.Packages, "findings", len(report.Findings))
	}

	var found []store.Found
	for _, finding := range report.Findings {
		found = append(found, store.Found{Finding: finding, Image: server.Name})
	}
	image := store.Image{Name: server.Name, Packages: report.Packages, Failed: err != nil}

	return j.save(
		map[string][]store.Found{server.App(): found},
		map[string][]store.Image{server.App(): {image}},
		time.Now())
}

// checkServer also remembers the key of a server it reaches for the first time.
func (j Job) checkServer(ctx context.Context, server store.Server) (scanner.Report, error) {
	return j.Scanner.ScanList(ctx, func(ctx context.Context, list io.Writer) error {
		hostKey, err := j.Servers.Scan(ctx, remote.Server{Address: server.Address, HostKey: server.HostKey}, list)
		if server.HostKey == "" && hostKey != "" {
			return errors.Join(err, j.Store.TrustHostKey(server.Name, hostKey))
		}
		return err
	})
}
