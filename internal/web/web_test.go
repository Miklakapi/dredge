package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Miklakapi/weblogin"

	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/icons"
	"github.com/Miklakapi/dredge/internal/probe"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

type scans struct{ scanned, checked int }

func (s *scans) RunVulnerabilities()         { s.scanned++ }
func (s *scans) RunUpdates()                 { s.checked++ }
func (s *scans) RunServer(string)            { s.scanned++ }
func (s *scans) RunRepository(string)        { s.scanned++ }
func (s *scans) RunRepositoryUpdates(string) { s.checked++ }
func (s *scans) RunServerUpdates(string)     { s.checked++ }
func (s *scans) Scanning() bool              { return s.scanned > 0 }
func (s *scans) Checking() bool              { return s.checked > 0 }

func handler(t *testing.T) (http.Handler, store.Store) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "dredge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.AddMCPToken("test", hashToken(mcpToken)); err != nil {
		t.Fatal(err)
	}

	cfg := config.WebConfig{Login: weblogin.Config{LoginAttempts: 3, BlockFor: time.Hour}}
	h, err := New(cfg, db, func(r store.Record) bool { return r.Exploited }, &scans{}, icons.New("testdata/icons"))
	if err != nil {
		t.Fatal(err)
	}
	return h, db
}

func request(h http.Handler, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}

	response := httptest.NewRecorder()
	h.ServeHTTP(response, r)
	return response
}

const password = `{"password": "long enough"}`

// logIn sets the password of a new dredge and returns the access and refresh cookies.
func logIn(t *testing.T, h http.Handler) (*http.Cookie, *http.Cookie) {
	t.Helper()
	response := request(h, http.MethodPost, "/api/account", password)
	if response.Code != http.StatusNoContent {
		t.Fatalf("set up: %d", response.Code)
	}
	cookies := response.Result().Cookies()
	return cookies[0], cookies[1]
}

func findingsStatus(h http.Handler, cookies ...*http.Cookie) int {
	return request(h, http.MethodGet, "/api/findings", "", cookies...).Code
}

func TestDataNeedsALogin(t *testing.T) {
	h, _ := handler(t)

	if findingsStatus(h) != http.StatusUnauthorized {
		t.Error("data before there is a password")
	}

	access, _ := logIn(t, h)

	if findingsStatus(h) != http.StatusUnauthorized || findingsStatus(h, access) != http.StatusOK {
		t.Error("data needs the access token")
	}
	if code := request(h, http.MethodGet, "/", "").Code; code != http.StatusOK {
		t.Errorf("the login page: %d", code)
	}
}

func TestThePasswordIsSetOnTheFirstVisit(t *testing.T) {
	h, _ := handler(t)
	logIn(t, h)

	if code := request(h, http.MethodPost, "/api/account", password).Code; code != http.StatusConflict {
		t.Errorf("set up again: %d", code)
	}
	if code := request(h, http.MethodPost, "/api/login", password).Code; code != http.StatusNoContent {
		t.Errorf("login: %d", code)
	}
}

func TestResettingThePasswordLogsOut(t *testing.T) {
	h, db := handler(t)
	access, _ := logIn(t, h)

	if err := db.ResetPassword(); err != nil {
		t.Fatal(err)
	}

	if findingsStatus(h, access) != http.StatusUnauthorized {
		t.Error("still logged in")
	}
}

func TestFindings(t *testing.T) {
	h, db := handler(t)
	cookie, _ := logIn(t, h)

	load := func() findingsResponse {
		var response findingsResponse
		if err := json.Unmarshal(request(h, http.MethodGet, "/api/findings", "", cookie).Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response
	}

	if response := load(); response.LastScan != nil || response.Findings == nil {
		t.Fatalf("before the first scan: %+v", response)
	}

	found := store.Found{Image: "nginx:1", Finding: scanner.Finding{ID: "CVE-1", Package: "nginx", Exploited: true}}
	if _, err := db.Save("proxy", []store.Found{found}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordScan(store.Scan{AppsChecked: time.Now(), Finished: time.Now(), Images: 1}); err != nil {
		t.Fatal(err)
	}

	if err := db.SaveImages("proxy", []store.Image{{Name: "nginx:1", Packages: 7}}, time.Now()); err != nil {
		t.Fatal(err)
	}

	if response := load(); response.UpdatesChecked != nil || len(response.Versions) != 0 {
		t.Fatalf("before the first look for updates: %+v", response)
	}
	newer := store.Versions{Image: "nginx:1", Source: "https://github.com/nginx/nginx", Checked: time.Now()}
	newer.Minor = "1.5"
	if err := db.SaveVersions([]store.Versions{newer}); err != nil {
		t.Fatal(err)
	}

	response := load()
	if response.UpdatesChecked == nil || len(response.Versions) != 1 || response.Versions[0].App != "proxy" || response.Versions[0].Minor != "1.5" {
		t.Errorf("versions = %+v", response.Versions)
	}
	if err := db.AddServer("pi", "10.0.0.2"); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour).Truncate(time.Second)
	err := db.SaveServerUpdates([]store.ServerUpdates{
		{Server: "pi", Probe: "v1.2.0", Checked: later, Packages: []probe.Upgrade{{Name: "tzdata", From: "1", To: "2", Security: true}}},
		{Server: "gone", Probe: "v1.2.0", Checked: later},
	})
	if err != nil {
		t.Fatal(err)
	}
	if response := load(); len(response.ServerUpdates) != 1 || response.ServerUpdates[0].App != "server:pi" ||
		response.ServerUpdates[0].Packages[0] != (packageResponse{Name: "tzdata", From: "1", To: "2", Security: true}) ||
		!response.UpdatesChecked.Equal(later) {
		t.Errorf("server updates = %+v, checked %v", response.ServerUpdates, response.UpdatesChecked)
	}

	if len(response.Images) != 1 || response.Images[0].Packages != 7 {
		t.Errorf("images = %+v", response.Images)
	}
	if response.LastScan == nil || len(response.Findings) != 1 {
		t.Fatalf("response = %+v", response)
	}
	if f := response.Findings[0]; f.App != "proxy" || f.CVE != "CVE-1" || !f.Urgent || f.Ignore != nil || f.Seen {
		t.Errorf("finding = %+v", f)
	}
}

func TestActions(t *testing.T) {
	h, db := handler(t)
	cookie, _ := logIn(t, h)

	found := []store.Found{
		{Image: "nginx:1", Finding: scanner.Finding{ID: "CVE-1", Package: "nginx", Exploited: true}},
		{Image: "nginx:1", Finding: scanner.Finding{ID: "CVE-2", Package: "zlib"}},
	}
	if _, err := db.Save("proxy", found, time.Now()); err != nil {
		t.Fatal(err)
	}

	post := func(path, body string, want int) {
		t.Helper()
		if code := request(h, http.MethodPost, path, body, cookie).Code; code != want {
			t.Errorf("%s %s: %d, want %d", path, body, code, want)
		}
	}
	records := func() []store.Record {
		list, err := db.Findings(time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return list
	}

	post("/api/read", `[{"app": "proxy", "cve": "CVE-1"}, {"app": "proxy", "cve": "CVE-2"}]`, 204)
	list := records()
	if !list[0].Seen || !list[1].Seen || !list[0].Alerted || list[1].Alerted {
		t.Errorf("only the urgent one stops alerting: %+v", list)
	}

	post("/api/ignore", `{"targets": [{"app": "proxy", "cve": "CVE-1"}], "reason": " "}`, 400)
	post("/api/ignore", `{"targets": [{"app": "proxy", "cve": "CVE-1"}], "reason": "x", "until": "soon"}`, 400)
	post("/api/ignore", `{"targets": [{"app": "proxy", "cve": "CVE-1"}], "reason": "x", "until": "2020-01-01"}`, 400)
	post("/api/ignore", `{"targets": [{"app": "proxy", "cve": "CVE-1"}], "reason": "not used", "until": "2099-01-31"}`, 204)

	want := time.Date(2099, 2, 1, 0, 0, 0, 0, time.Local)
	if rule := records()[0].Ignored; rule == nil || !rule.Until.Equal(want) {
		t.Errorf("the last day counts: %+v", rule)
	}

	post("/api/restore", `[{"app": "proxy", "cve": "CVE-1"}]`, 204)
	if records()[0].Ignored != nil {
		t.Error("still ignored")
	}

	post("/api/scan", "", 202)
	post("/api/check-updates", "", 202)
	post("/api/servers/pi/check-updates", "", 202)
	for _, path := range []string{"/api/scan", "/api/check-updates", "/api/servers/pi/check-updates", "/api/read", "/api/ignore", "/api/restore"} {
		if code := request(h, http.MethodPost, path, "{}").Code; code != 401 {
			t.Errorf("%s without login: %d", path, code)
		}
	}
}
