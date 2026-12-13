package web

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestGuardBlocksForAWhile(t *testing.T) {
	g := &guard{attempts: 3, blockFor: time.Hour, failures: map[netip.Addr]failures{}}
	now := time.Now()
	address, other := netip.MustParseAddr("192.168.1.5"), netip.MustParseAddr("192.168.1.6")

	try := func(a netip.Addr, after time.Duration, password bool) (bool, time.Duration) {
		return g.try(a, now.Add(after), func() bool { return password })
	}

	try(address, 0, false)
	try(address, 0, false)
	if ok, _ := try(address, 0, true); !ok {
		t.Fatal("blocked below the limit")
	}

	// A good login started the count again.
	try(address, 0, false)
	try(address, 0, false)
	if _, blocked := try(address, 0, false); blocked != time.Hour {
		t.Errorf("third failure: blocked = %v", blocked)
	}
	if ok, blocked := try(address, 20*time.Minute, true); ok || blocked != 40*time.Minute {
		t.Errorf("while blocked: %v, %v", ok, blocked)
	}
	if ok, _ := try(other, 20*time.Minute, true); !ok {
		t.Error("another address is blocked")
	}
	if ok, _ := try(address, time.Hour, true); !ok {
		t.Error("still blocked after the time")
	}
}

func TestGuardWithoutLimit(t *testing.T) {
	g := &guard{attempts: -1, blockFor: time.Hour, failures: map[netip.Addr]failures{}}

	for range 20 {
		if _, blocked := g.try(netip.Addr{}, time.Now(), func() bool { return false }); blocked != 0 {
			t.Fatalf("blocked = %v", blocked)
		}
	}
}

func TestClientAddress(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}

	for _, test := range []struct{ remote, forwarded, want string }{
		{"192.168.1.5:1000", "", "192.168.1.5"},
		{"192.168.1.5:1000", "10.0.0.1", "192.168.1.5"}, // Not a proxy, so it may lie.
		{"172.17.0.2:1000", "192.168.1.5", "192.168.1.5"},
		{"172.17.0.2:1000", "10.6.6.6, 192.168.1.5", "192.168.1.5"}, // The first one is made up.
		{"172.17.0.2:1000", "", "172.17.0.2"},
		{"[::ffff:172.17.0.2]:1000", "192.168.1.5", "192.168.1.5"},
	} {
		r := httptest.NewRequest("POST", "/api/login", nil)
		r.RemoteAddr = test.remote
		if test.forwarded != "" {
			r.Header.Set("X-Forwarded-For", test.forwarded)
		}

		if got := clientAddress(r, proxies).String(); got != test.want {
			t.Errorf("%+v: got %s", test, got)
		}
	}
}
