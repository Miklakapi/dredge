package web

import (
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Miklakapi/dredge/internal/config"
)

// guard blocks an address for a while after too many wrong passwords. It is kept in
// memory, so a restart lets everybody in again.
type guard struct {
	attempts int // -1 means no limit.
	blockFor time.Duration
	delay    time.Duration // After a wrong password.

	lock     sync.Mutex
	failures map[netip.Addr]failures
}

type failures struct {
	count int
	last  time.Time
}

func newGuard(cfg config.WebConfig) *guard {
	return &guard{attempts: cfg.LoginAttempts, blockFor: cfg.BlockFor, delay: retryDelay, failures: map[netip.Addr]failures{}}
}

// try runs the password check of an address, unless it is blocked. All tries wait in
// one line, so parallel requests cannot get more of them than the limit allows.
func (g *guard) try(address netip.Addr, now time.Time, check func() bool) (ok bool, blocked time.Duration) {
	g.lock.Lock()
	defer g.lock.Unlock()

	g.forgetOld(now)

	failed := g.failures[address]
	if g.reached(failed.count) {
		return false, failed.last.Add(g.blockFor).Sub(now)
	}

	if check() {
		delete(g.failures, address)
		return true, 0
	}

	g.failures[address] = failures{count: failed.count + 1, last: now}
	time.Sleep(g.delay)

	if g.reached(failed.count + 1) {
		// Logged once, however long the address keeps trying.
		slog.Warn("address blocked", "address", address, "for", g.blockFor)
		return false, g.blockFor
	}
	return false, 0
}

func (g *guard) reached(count int) bool {
	return g.attempts > 0 && count >= g.attempts
}

// A block ends, and old mistakes are forgiven, after the same time.
func (g *guard) forgetOld(now time.Time) {
	for address, failed := range g.failures {
		if now.Sub(failed.last) >= g.blockFor {
			delete(g.failures, address)
		}
	}
}

// clientAddress is who asks. Behind a trusted proxy it is the one the proxy names in
// X-Forwarded-For. Anybody else could write there whatever they like.
func clientAddress(r *http.Request, proxies []netip.Prefix) netip.Addr {
	remote, _ := netip.ParseAddrPort(r.RemoteAddr)
	address := remote.Addr().Unmap()

	trusted := func(a netip.Addr) bool {
		return slices.ContainsFunc(proxies, func(p netip.Prefix) bool { return p.Contains(a) })
	}

	// Every proxy appends the address it was asked from, so the list is read from the end.
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(forwarded) - 1; i >= 0 && trusted(address); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(forwarded[i]))
		if err != nil {
			break
		}
		address = next.Unmap()
	}

	return address
}
