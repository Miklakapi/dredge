package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/config"
	"github.com/Miklakapi/dredge/internal/icons"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

type scans struct{ asked int }

func (s *scans) RunNow()          { s.asked++ }
func (s *scans) RunServer(string) { s.asked++ }
func (s *scans) Running() bool    { return s.asked > 0 }

func handler(t *testing.T) (http.Handler, store.Store) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "dredge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	cfg := config.WebConfig{Username: "admin", Password: "secret", LoginAttempts: 3, BlockFor: time.Hour, MCPToken: mcpToken}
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

// logIn returns the access and refresh cookies.
func logIn(t *testing.T, h http.Handler) (*http.Cookie, *http.Cookie) {
	t.Helper()
	response := request(h, http.MethodPost, "/api/login", `{"username": "admin", "password": "secret"}`)
	if response.Code != http.StatusNoContent {
		t.Fatalf("login: %d", response.Code)
	}
	cookies := response.Result().Cookies()
	return cookies[0], cookies[1]
}

func findingsStatus(h http.Handler, cookies ...*http.Cookie) int {
	return request(h, http.MethodGet, "/api/findings", "", cookies...).Code
}

func refreshStatus(h http.Handler, cookies ...*http.Cookie) int {
	return request(h, http.MethodPost, "/api/refresh", "", cookies...).Code
}

func TestDataNeedsAccessToken(t *testing.T) {
	h, _ := handler(t)
	access, refresh := logIn(t, h)

	for _, cookie := range []*http.Cookie{access, refresh} {
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Secure {
			t.Errorf("cookie over HTTP = %+v", cookie)
		}
	}

	forged := &http.Cookie{Name: access.Name, Value: access.Value + "x"}
	posing := &http.Cookie{Name: access.Name, Value: refresh.Value}

	if findingsStatus(h) != 401 || findingsStatus(h, forged) != 401 || findingsStatus(h, posing) != 401 {
		t.Error("data without a valid access token")
	}
	if findingsStatus(h, access) != 200 {
		t.Error("no data with an access token")
	}
	if code := request(h, http.MethodGet, "/", "").Code; code != http.StatusOK {
		t.Errorf("the login page: %d", code)
	}
}

func TestRefreshTokenWorksOnce(t *testing.T) {
	h, _ := handler(t)
	_, refresh := logIn(t, h)

	response := request(h, http.MethodPost, "/api/refresh", "", refresh)
	if response.Code != http.StatusNoContent {
		t.Fatalf("refresh: %d", response.Code)
	}
	fresh := response.Result().Cookies()

	if findingsStatus(h, fresh[0]) != 200 {
		t.Error("the new access token does not work")
	}
	if refreshStatus(h, refresh) != 401 {
		t.Error("a used refresh token works again")
	}
	if refreshStatus(h, fresh[1]) != 204 {
		t.Error("the new refresh token does not work")
	}
}

func TestLogoutEndsRefreshToken(t *testing.T) {
	h, _ := handler(t)
	_, refresh := logIn(t, h)

	request(h, http.MethodPost, "/api/logout", "", refresh)

	if refreshStatus(h, refresh) != 401 {
		t.Error("a logged out refresh token works")
	}
}

func TestWrongLogin(t *testing.T) {
	h, _ := handler(t)

	for _, body := range []string{`{"username": "admin", "password": "wrong"}`, `{"username": "x", "password": "secret"}`} {
		response := request(h, http.MethodPost, "/api/login", body)
		if response.Code != http.StatusUnauthorized || len(response.Result().Cookies()) != 0 {
			t.Errorf("%s: %d", body, response.Code)
		}
	}
}

func TestBlockedLogin(t *testing.T) {
	h, _ := handler(t)
	code := func(password string) int {
		return request(h, http.MethodPost, "/api/login", `{"username": "admin", "password": "`+password+`"}`).Code
	}

	for _, want := range []int{401, 401, 429, 429} {
		if got := code("wrong"); got != want {
			t.Errorf("wrong password: %d, want %d", got, want)
		}
	}
	if got := code("secret"); got != 429 {
		t.Errorf("right password while blocked: %d", got)
	}
}

func TestTokenEnds(t *testing.T) {
	_, db := handler(t)
	signer, err := newTokens(config.WebConfig{Username: "admin", Password: "secret"}, db)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := newTokens(config.WebConfig{Username: "admin", Password: "other"}, db)
	if err != nil {
		t.Fatal(err)
	}

	for age, want := range map[time.Duration]bool{time.Minute: true, time.Hour: false} {
		signed, _, err := signer.issue(accessToken, time.Now().Add(-age))
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: accessToken.cookie, Value: signed})

		if _, ok := signer.read(r, accessToken); ok != want {
			t.Errorf("after %s: valid = %v", age, ok)
		}
		if _, ok := changed.read(r, accessToken); ok {
			t.Error("the token survived a password change")
		}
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

	response := load()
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
	for _, path := range []string{"/api/scan", "/api/read", "/api/ignore", "/api/restore"} {
		if code := request(h, http.MethodPost, path, "{}").Code; code != 401 {
			t.Errorf("%s without login: %d", path, code)
		}
	}
}
