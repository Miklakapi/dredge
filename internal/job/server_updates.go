package job

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Miklakapi/dredge/internal/probe"
	"github.com/Miklakapi/dredge/internal/remote"
	"github.com/Miklakapi/dredge/internal/store"
)

// serverAnswer is what a server said about its packages, or why it did not.
type serverAnswer struct {
	server  store.Server
	updates store.ServerUpdates
	hostKey string // Empty when the server was not reached.
}

// runServerUpdates asks the servers at once, as each one does the work on its own,
// and logs what is new. Only the named server is asked, when there is a name.
func (j Job) runServerUpdates(ctx context.Context, only string) error {
	if j.Servers == nil {
		return nil
	}

	servers, err := j.Store.Servers()
	if err != nil {
		return err
	}
	before, err := j.Store.AllServerUpdates()
	if err != nil {
		return err
	}

	// The others keep what they said, as the save replaces everything.
	var saved []store.ServerUpdates
	var asked []store.Server
	for _, server := range servers {
		if only == "" || server.Name == only {
			asked = append(asked, server)
		} else if u, known := before[server.Name]; known {
			saved = append(saved, u)
		}
	}

	now := time.Now()
	answers := make([]serverAnswer, len(asked))
	var asking sync.WaitGroup
	for i, server := range asked {
		asking.Go(func() { answers[i] = j.askServer(ctx, server, before[server.Name], now) })
	}
	asking.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// Alone, as the database is not written by many at once.
	for _, answer := range answers {
		if same, err := j.stillThere(answer.server); err != nil || !same {
			if err != nil {
				return err
			}
			continue // Removed or moved in the meantime.
		}
		if err := j.rememberKey(answer.server, answer.hostKey); err != nil {
			return err
		}

		logUpdates(before[answer.server.Name], answer.updates)
		saved = append(saved, answer.updates)
	}

	return j.Store.SaveServerUpdates(saved)
}

// askServer keeps what the server said earlier when it does not answer, so its return
// is not announced as news.
func (j Job) askServer(ctx context.Context, server store.Server, before store.ServerUpdates, now time.Time) serverAnswer {
	target := remote.Server{Address: server.Address, HostKey: server.HostKey}
	updates, hostKey, err := j.Servers.Updates(ctx, target)

	if err != nil {
		before.Server, before.Problem = server.Name, problemOf(err)
		return serverAnswer{server: server, updates: before, hostKey: hostKey}
	}

	return serverAnswer{
		server:  server,
		hostKey: hostKey,
		updates: store.ServerUpdates{Server: server.Name, Probe: updates.Probe, Packages: updates.Packages, Checked: now},
	}
}

func problemOf(err error) string {
	if errors.Is(err, remote.ErrUnreachable) {
		return "the server did not answer"
	}

	return err.Error()
}

func logUpdates(before, now store.ServerUpdates) {
	log := slog.With("server", now.Server)

	if now.Problem != "" && now.Problem != before.Problem {
		log.Info("server updates not checked", "reason", now.Problem)
	}
	if now.Problem == "" && len(now.Packages) > 0 && !sameUpdates(before.Packages, now.Packages) {
		log.Info("newer package versions", "packages", len(now.Packages), "security", now.Security())
	}
}

// sameUpdates tells whether the same versions are on offer, whatever the order.
func sameUpdates(a, b []probe.Upgrade) bool {
	order := func(x, y probe.Upgrade) int {
		return cmp.Or(strings.Compare(x.Name, y.Name), strings.Compare(x.To, y.To))
	}

	return slices.Equal(slices.SortedFunc(slices.Values(a), order), slices.SortedFunc(slices.Values(b), order))
}
