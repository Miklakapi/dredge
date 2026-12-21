package web

import (
	"encoding/csv"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

func TestExportedCellsAreNotFormulas(t *testing.T) {
	rows := inert([][]string{{"=1+1", "+1", "-1", "@SUM(A1)", "\tx", "\rx", "1-1", "", "plain"}})

	want := []string{"'=1+1", "'+1", "'-1", "'@SUM(A1)", "'\tx", "'\rx", "1-1", "", "plain"}
	if !slices.Equal(rows[0], want) {
		t.Errorf("rows = %q", rows[0])
	}
}

func TestExport(t *testing.T) {
	h, db := handler(t)
	access, _ := logIn(t, h)

	now := time.Now()
	for app, list := range map[string][]store.Found{
		"web": {found("CVE-1", "high", "openssl", "1.1", true), found("CVE-2", "low", "zlib", "", false)},
		"db":  {found("CVE-3", "critical", "tar", "", false)},
	} {
		if _, err := db.Save(app, list, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SaveImages("web", []store.Image{{Name: "nginx:1", Packages: 1}, {Name: "own:1", Failed: true}}, now); err != nil {
		t.Fatal(err)
	}
	if err := db.AddServer("pi", "10.0.0.2"); err != nil {
		t.Fatal(err)
	}
	if err := db.Ignore(store.Ignore{Reason: `not "used", really`}, store.Vulnerability{App: "web", CVE: "CVE-2"}); err != nil {
		t.Fatal(err)
	}

	export := func(path string) []string {
		t.Helper()
		response := request(h, http.MethodGet, path, "", access)
		rows, err := csv.NewReader(response.Body).ReadAll()
		if err != nil || response.Code != http.StatusOK || !slices.Equal(rows[0], columns) {
			t.Fatalf("%s: %d, %v", path, response.Code, err)
		}
		var short []string
		for _, row := range rows[1:] {
			short = append(short, strings.Join([]string{row[0], row[1], row[4], row[10], row[11]}, "|"))
		}
		return short
	}

	web := []string{"web|||not scanned|", "web|CVE-1|true|unread|", `web|CVE-2|false|ignored|not "used", really`}
	all := append([]string{web[0], "server:pi|||not scanned|", "db|CVE-3|false|unread|"}, web[1:]...)

	if got := export("/api/export.csv"); !slices.Equal(got, all) {
		t.Errorf("all = %q", got)
	}
	if got := export("/api/export.csv?app=web"); !slices.Equal(got, web) {
		t.Errorf("one app = %q", got)
	}
	if code := request(h, http.MethodGet, "/api/export.csv", "").Code; code != http.StatusUnauthorized {
		t.Errorf("without a login: %d", code)
	}
}
