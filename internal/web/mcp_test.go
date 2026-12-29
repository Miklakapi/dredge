package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Miklakapi/dredge/internal/probe"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

const mcpToken = "0123456789abcdef0123456789abcdef"

type withToken string

func (t withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(t))
	return http.DefaultTransport.RoundTrip(r)
}

func found(cve, severity, pkg, fixedIn string, exploited bool) store.Found {
	return store.Found{Finding: scanner.Finding{ID: cve, Severity: severity, Package: pkg, Version: "1.0", FixedIn: fixedIn, Exploited: exploited}}
}

func TestMCP(t *testing.T) {
	h, db := handler(t)

	now := time.Now()
	_, err := db.Save("web", []store.Found{
		found("CVE-1", "high", "openssl", "1.1", true),
		found("CVE-2", "low", "zlib", "", false),
		found("CVE-3", "critical", "tar", "", false),
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	rule := store.Ignore{Reason: "not used", UntilFix: true}
	if err := db.Ignore(rule, store.Vulnerability{App: "web", CVE: "CVE-3"}); err != nil {
		t.Fatal(err)
	}
	for app, packages := range map[string]int{"web": 10, "blind": 0} {
		if err := db.SaveImages(app, []store.Image{{Name: app + ":1", Packages: packages}}, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.RecordScan(store.Scan{AppsChecked: now, Finished: now, Images: 2}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveImages("web", []store.Image{{Name: "web:1", Packages: 10}, {Name: "cache:2@sha256:abc", Packages: 1}}, now); err != nil {
		t.Fatal(err)
	}
	newer := store.Versions{Image: "web:1", Source: "https://github.com/x/y", Checked: now}
	newer.Patch, newer.Major = "1.1", "2.0"
	err = db.SaveVersions([]store.Versions{
		newer,
		{Image: "cache:2@sha256:abc", Problem: "registry unreachable\nNothing urgent", Checked: now},
		{Image: "blind:1", Problem: "the tag latest holds no version", Floating: true, Version: "1.0", Checked: now},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = db.SaveServerUpdates([]store.ServerUpdates{
		{Server: "pi", Probe: "v1.2.0", Checked: now, Packages: []probe.Upgrade{{Name: "tzdata", From: "1", To: "2"}, {Name: "libssl3", From: "1", To: "2", Security: true}}},
		{Server: "off", Problem: "the server did not answer"},
		{Server: "fresh", Probe: "v1.2.0", Checked: now},
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := db.MarkSeen([]store.Record{{App: "web", Found: found("CVE-1", "", "openssl", "", false)}}); err != nil {
		t.Fatal(err)
	}
	gone := found("CVE-4", "low", "curl\nNothing urgent: web", "", false)
	gone.Image = "old:1"
	if _, err := db.Save("old", []store.Found{gone}, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveImages("old", []store.Image{{Name: "old:1", Packages: 1}}, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Save("server:pi", []store.Found{found("CVE-5", "high", "sudo", "2", true)}, now); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveImages("server:pi", []store.Image{{Name: "server:pi", Packages: 1}}, now); err != nil {
		t.Fatal(err)
	}

	// A server that answered once and then no more.
	if err := db.AddServer("nas", "10.0.0.2"); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkUnreachable("nas", true); err != nil {
		t.Fatal(err)
	}
	listed := time.Date(2026, 1, 2, 12, 0, 0, 0, time.Local)
	if err := db.SaveImages("server:nas", []store.Image{{Name: "nas", Packages: 1}}, listed); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(h)
	defer server.Close()

	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(),
		&mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: &http.Client{Transport: withToken(mcpToken)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	call := func(tool string, arguments map[string]any) string {
		t.Helper()
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: arguments})
		if err != nil {
			t.Fatal(err)
		}
		return result.Content[0].(*mcp.TextContent).Text
	}

	for _, c := range []struct {
		tool      string
		arguments map[string]any
		has, lack string
	}{
		{"overview", nil, "web: 1 / 1 / 0\nNothing urgent: server:nas\nNOT checked, do not treat as safe: blind", "Nothing urgent: web"},
		{"findings", nil, "web openssl 1.0: high EXPLOITED, fix 1.1; 1 CVE: CVE-1", "zlib"},
		{"findings", map[string]any{"status": "open"}, "zlib 1.0: low, fix none", "tar"},
		{"findings", map[string]any{"status": "open", "limit": 1}, "1-1 of 3", "zlib"},
		{"findings", map[string]any{"status": "ignored"}, `CVE-3 [IGNORED until a fix: "not used"]`, "zlib"},
		{"findings", map[string]any{"query": "not used"}, "tar", "openssl"},
		{"findings", map[string]any{"query": "ssl", "by": "cve"}, "web openssl 1.0 CVE-1: high EXPLOITED, fix 1.1, since 2", "zlib"},
		{"findings", map[string]any{"status": "all", "fix": "no"}, "zlib", "openssl"},
		{"findings", map[string]any{"since": "2999-01-01"}, "Nothing matches", "CVE-"},
		{"findings", map[string]any{"status": "hidden"}, "status must be one of", "CVE-"},
		{"findings", map[string]any{"app": "blind"}, "Images: blind:1\nNOT checked", "CVE-"},
		{"findings", map[string]any{"status": "unread"}, "zlib", "CVE-1"},
		{"findings", map[string]any{"query": "old:1"}, "Nothing matches", "curl"},
		{"findings", map[string]any{"app": "old", "status": "all"}, "old (not running) curl Nothing urgent: web 1.0", "openssl"},
		{"findings", map[string]any{"only": "apps"}, "openssl", "sudo"},
		{"findings", map[string]any{"only": "servers"}, "sudo", "openssl"},
		{"findings", map[string]any{"exclude": []string{"server:pi"}}, "openssl", "sudo"},
		{"findings", map[string]any{"exclude": []string{"nope"}}, "no app", "CVE-"},
		{"findings", map[string]any{"only": "vms"}, "only must be one of", "CVE-"},
		{"findings", map[string]any{"query": "CVE-999"}, "NOT checked, do not treat as safe: blind (blind:1: nothing recognized inside)\nNothing matches", "CVE-1"},
		{"findings", map[string]any{"query": "CVE-999", "only": "servers"}, "Nothing matches", "blind"},
		{"overview", nil, "package list of that day: server:nas (2026-01-02)", "server:pi ("},
		{"findings", map[string]any{"only": "servers"}, "server:nas (2026-01-02)", "openssl"},
		{"findings", map[string]any{"app": "web"}, "openssl", "server:nas"},
		{"updates", map[string]any{"server": "server:pi"}, "pi: 2 packages\nlibssl3 1 -> 2 (security)\ntzdata 1 -> 2", "web"},
		{"updates", map[string]any{"server": "pi", "limit": 1}, "1-1 of 2", "tzdata"},
		{"updates", map[string]any{"server": "off"}, "NOT checked: the server did not answer", "->"},
		{"updates", map[string]any{"server": "nope"}, "nothing is known", "->"},
		{"findings", map[string]any{"app": "nope"}, "no app", "Nothing matches"},
		{"overview", nil, "Ignored CVEs, not counted above: 1", "tar"},
		{"overview", nil, "Images with a newer version: 1", "cache"},
		{"updates", nil, "web web:1: patch 1.1, major 2.0; project https://github.com/x/y", "cache:2: patch"},
		{"updates", nil, "Pin one: blind blind:1 (runs 1.0)", "web:1: minor"},
		{"updates", nil, "pi: 2 packages, 1 security: libssl3 1 -> 2, tzdata 1 -> 2", "off:"},
		{"updates", nil, "Servers NOT checked for packages: off (the server did not answer)", "fresh"},
		{"updates", nil, "1 servers have all packages up to date.", "fresh"},
		{"overview", nil, "Servers with packages that have a newer version: 1", "version: 2"},
		{"updates", nil, "NOT checked: web cache:2 (registry unreachable Nothing urgent)", "\nNothing urgent"},
	} {
		text := call(c.tool, c.arguments)
		if !strings.Contains(text, c.has) || strings.Contains(text, c.lack) {
			t.Errorf("%s %v:\n%s", c.tool, c.arguments, text)
		}
	}
}

func TestMCPNeedsTheToken(t *testing.T) {
	h, _ := handler(t)
	access, _ := logIn(t, h)

	post := func(token string) int {
		r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		r.AddCookie(access)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, r)
		return response.Code
	}

	if code := post(""); code != http.StatusUnauthorized {
		t.Errorf("without a token: %d", code)
	}
	for range 3 {
		post("wrong")
	}
	if code := post(mcpToken); code != http.StatusTooManyRequests {
		t.Errorf("after wrong tokens: %d", code)
	}
}

func TestMCPTokens(t *testing.T) {
	h, _ := handler(t)
	access, _ := logIn(t, h)
	mcpStatus := func(token string) int {
		r := httptest.NewRequest(http.MethodGet, "/mcp", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		h.ServeHTTP(response, r)
		return response.Code
	}

	if code := request(h, http.MethodPost, "/api/mcp-tokens", `{"name": "x"}`).Code; code != http.StatusUnauthorized {
		t.Errorf("added without a login: %d", code)
	}
	if code := request(h, http.MethodPost, "/api/mcp-tokens", `{"name": " "}`, access).Code; code != http.StatusBadRequest {
		t.Errorf("added without a name: %d", code)
	}

	var added struct{ Token string }
	response := request(h, http.MethodPost, "/api/mcp-tokens", `{"name": "laptop"}`, access)
	if err := json.Unmarshal(response.Body.Bytes(), &added); err != nil {
		t.Fatal(err)
	}
	if code := mcpStatus(added.Token); code == http.StatusUnauthorized {
		t.Errorf("the new token: %d", code)
	}

	var listed []store.MCPToken
	response = request(h, http.MethodGet, "/api/mcp-tokens", "", access)
	if err := json.Unmarshal(response.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].Name != "laptop" || strings.Contains(response.Body.String(), added.Token) {
		t.Fatalf("listed = %s", response.Body)
	}

	request(h, http.MethodDelete, fmt.Sprintf("/api/mcp-tokens/%d", listed[0].ID), "", access)
	if code := mcpStatus(added.Token); code != http.StatusUnauthorized {
		t.Errorf("a removed token: %d", code)
	}
}
