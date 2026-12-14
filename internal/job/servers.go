package job

import (
	"bytes"
	"compress/gzip"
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

// A server that is off is not an error. Its last list is checked instead.
func (j Job) scanServer(ctx context.Context, server store.Server) error {
	log := slog.With("server", server.Name)

	var list bytes.Buffer
	report, err := j.checkServer(ctx, server, &list)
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
		return j.checkLastList(ctx, server)
	case err != nil:
		log.Error("server not scanned", "error", err)
	default:
		log.Info("server scanned", "packages", report.Packages, "findings", len(report.Findings))
		if err := j.Store.SaveList(server.Name, list.Bytes()); err != nil {
			return err
		}
	}

	image := store.Image{Name: server.Name, Packages: report.Packages, Failed: err != nil}

	return j.save(
		map[string][]store.Found{server.App(): foundOn(server, report)},
		map[string][]store.Image{server.App(): {image}},
		time.Now())
}

// checkServer also keeps a compressed copy of the list, and remembers the key of a server
// it reaches for the first time.
func (j Job) checkServer(ctx context.Context, server store.Server, packed *bytes.Buffer) (scanner.Report, error) {
	return j.Scanner.ScanList(ctx, func(ctx context.Context, list io.Writer) error {
		zip := gzip.NewWriter(packed)
		target := remote.Server{Address: server.Address, HostKey: server.HostKey}
		hostKey, err := j.Servers.Scan(ctx, target, io.MultiWriter(list, zip))
		err = errors.Join(err, zip.Close())
		if server.HostKey == "" && hostKey != "" {
			return errors.Join(err, j.Store.TrustHostKey(server.Name, hostKey))
		}
		return err
	})
}

// checkLastList matches what the server had at its last scan with the newest vulnerabilities.
// The date of that scan stays.
func (j Job) checkLastList(ctx context.Context, server store.Server) error {
	packed, err := j.Store.List(server.Name)
	if err != nil || packed == nil {
		return err
	}

	log := slog.With("server", server.Name)
	report, err := j.Scanner.ScanList(ctx, func(_ context.Context, list io.Writer) error {
		zip, err := gzip.NewReader(bytes.NewReader(packed))
		if err != nil {
			return err
		}
		_, err = io.Copy(list, zip)
		return err
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		log.Error("server not scanned", "error", err)
		return nil
	}

	added, err := j.Store.Save(server.App(), foundOn(server, report), time.Now())
	if err != nil {
		return err
	}
	log.Info("last list checked", "new", added)

	return nil
}

func foundOn(server store.Server, report scanner.Report) []store.Found {
	var found []store.Found
	for _, finding := range report.Findings {
		found = append(found, store.Found{Finding: finding, Image: server.Name})
	}

	return found
}
