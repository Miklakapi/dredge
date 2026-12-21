package job

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/Miklakapi/dredge/internal/remote"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

// Servers gets the package list of a server, and the packages of it that have a newer version.
// Both return the key of the server.
type Servers interface {
	Scan(ctx context.Context, server remote.Server, list io.Writer) (string, error)
	Updates(ctx context.Context, server remote.Server) (remote.Updates, string, error)
}

// serverList is what a server sent, or why it did not.
type serverList struct {
	server  store.Server
	packed  []byte // Compressed.
	hostKey string // Empty when the server was not reached.
	err     error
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
	if err := j.checkServer(ctx, j.fetchList(ctx, servers[i])); err != nil {
		return err
	}
	if err := j.alert(time.Now()); err != nil {
		return err
	}
	j.saveHistory(ctx, time.Now())

	return nil
}

// collectLists asks all servers at once, as each one does the work on its own.
// stop ends the collecting which is still going and waits for it.
func (j Job) collectLists(ctx context.Context) (lists []<-chan serverList, stop func(), err error) {
	servers, err := j.Store.Servers()
	if err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithCancel(ctx)
	var collecting sync.WaitGroup
	for _, server := range servers {
		list := make(chan serverList, 1)
		collecting.Go(func() { list <- j.fetchList(ctx, server) })
		lists = append(lists, list)
	}

	return lists, func() { cancel(); collecting.Wait() }, nil
}

// fetchList leaves the database alone, so many can run at once.
func (j Job) fetchList(ctx context.Context, server store.Server) serverList {
	ctx, cancel := context.WithTimeout(ctx, scanner.ServerTimeout)
	defer cancel()

	var packed bytes.Buffer
	zip := gzip.NewWriter(&packed)
	target := remote.Server{Address: server.Address, HostKey: server.HostKey}
	hostKey, err := j.Servers.Scan(ctx, target, zip)

	err = errors.Join(err, zip.Close())

	return serverList{server: server, packed: packed.Bytes(), hostKey: hostKey, err: err}
}

// One at a time, as matching takes a lot of memory.
func (j Job) checkServers(ctx context.Context, lists []<-chan serverList) error {
	for _, list := range lists {
		if err := j.checkServer(ctx, <-list); err != nil {
			return err
		}
	}

	return nil
}

// A server that is off is not an error. Its last list is checked instead.
func (j Job) checkServer(ctx context.Context, list serverList) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	server := list.server
	log := slog.With("server", server.Name)

	if same, err := j.stillThere(server); err != nil || !same {
		return err
	}
	if err := j.rememberKey(server, list.hostKey); err != nil {
		return err
	}

	unreachable := errors.Is(list.err, remote.ErrUnreachable)
	if err := j.Store.MarkUnreachable(server.Name, unreachable); err != nil {
		return err
	}
	if unreachable {
		log.Info("server unreachable")
		return j.checkLastList(ctx, server)
	}

	var report scanner.Report
	err := list.err
	if err == nil {
		report, err = j.match(ctx, list.packed)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if err != nil {
		log.Error("server not scanned", "error", err)
	} else {
		log.Info("server scanned", "packages", report.Packages, "findings", len(report.Findings))
		if err := j.Store.SaveList(server.Name, list.packed); err != nil {
			return err
		}
	}

	image := store.Image{Name: server.Name, Packages: report.Packages, Failed: err != nil}

	return j.save(
		map[string][]store.Found{server.App(): foundOn(server, report)},
		map[string][]store.Image{server.App(): {image}},
		time.Now())
}

// rememberKey keeps the key of a server which is reached for the first time.
func (j Job) rememberKey(server store.Server, hostKey string) error {
	if server.HostKey != "" || hostKey == "" {
		return nil
	}

	return j.Store.TrustHostKey(server.Name, hostKey)
}

// stillThere is false for a server which was removed or moved while its list was collected.
func (j Job) stillThere(server store.Server) (bool, error) {
	servers, err := j.Store.Servers()

	return slices.ContainsFunc(servers, func(now store.Server) bool {
		return now.Name == server.Name && now.Address == server.Address
	}), err
}

// match checks a compressed list with the newest vulnerabilities.
func (j Job) match(ctx context.Context, packed []byte) (scanner.Report, error) {
	return j.Scanner.ScanList(ctx, func(_ context.Context, list io.Writer) error {
		zip, err := gzip.NewReader(bytes.NewReader(packed))
		if err != nil {
			return err
		}
		_, err = io.Copy(list, zip)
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
	report, err := j.match(ctx, packed)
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
