package web

import (
	"cmp"
	"encoding/csv"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

var columns = []string{
	"app", "cve", "severity", "exploited", "urgent", "package", "version", "fixed_in",
	"image", "first_seen", "status", "ignore_reason", "url",
}

// export answers with the findings as CSV, of one app or server, or of all.
func (s server) export(w http.ResponseWriter, r *http.Request) {
	rows, err := s.rows(r.URL.Query().Get("app"))
	if err != nil {
		fail(w, "cannot read the database", err)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// It fails only when the browser is gone.
	_ = csv.NewWriter(w).WriteAll(inert(rows))
}

// formulaStarts are the characters that make a spreadsheet take a cell for a formula.
const formulaStarts = "=+-@\t\r"

// inert makes a spreadsheet show the cells as text. A cell that begins like a formula would be
// run, and package names and the like come from images of others.
func inert(rows [][]string) [][]string {
	safe := make([][]string, len(rows))
	for i, row := range rows {
		safe[i] = make([]string, len(row))
		for j, cell := range row {
			safe[i][j] = cell
			if cell != "" && strings.ContainsRune(formulaStarts, rune(cell[0])) {
				safe[i][j] = "'" + cell
			}
		}
	}

	return safe
}

// rows start with what was not checked, so that it is not taken for clean.
// An empty app means all of them.
func (s server) rows(app string) ([][]string, error) {
	unchecked, err := s.unchecked()
	if err != nil {
		return nil, err
	}
	records, err := s.store.Findings(time.Now())
	if err != nil {
		return nil, err
	}

	rows := [][]string{columns}
	for _, image := range unchecked {
		if app == "" || app == image.App {
			rows = append(rows, uncheckedRow(image))
		}
	}
	for _, record := range records {
		if app == "" || app == record.App {
			rows = append(rows, s.findingRow(record))
		}
	}

	return rows, nil
}

// unchecked are the images of the running apps, the servers and the repositories that could
// not be checked, and the servers and repositories that have not been scanned yet.
func (s server) unchecked() ([]store.Image, error) {
	scan, err := s.store.LastScan()
	if err != nil {
		return nil, err
	}
	images, err := s.store.Images()
	if err != nil {
		return nil, err
	}
	servers, err := s.store.Servers()
	if err != nil {
		return nil, err
	}

	repositories, err := s.store.Repositories()
	if err != nil {
		return nil, err
	}

	var listed []store.Image // As they look before their first scan.
	for _, server := range servers {
		listed = append(listed, store.Image{App: server.App(), Name: server.Name, Failed: true})
	}
	for _, repository := range repositories {
		listed = append(listed, store.Image{App: repository.App(), Name: repository.Name, Failed: true})
	}
	for _, unscanned := range listed {
		if !slices.ContainsFunc(images, func(i store.Image) bool { return i.App == unscanned.App }) {
			images = append(images, unscanned)
		}
	}
	stopped := store.Gone(images, scan.AppsChecked)

	return slices.DeleteFunc(images, func(i store.Image) bool { return stopped[i.App] || i.Problem() == "" }), nil
}

func uncheckedRow(image store.Image) []string {
	row := make([]string, len(columns))
	row[slices.Index(columns, "app")] = image.App
	row[slices.Index(columns, "image")] = image.Name
	row[slices.Index(columns, "status")] = image.Problem()

	return row
}

func (s server) findingRow(r store.Record) []string {
	status, reason := "unread", ""
	if r.Seen {
		status = "read"
	}
	if r.Ignored != nil {
		status, reason = "ignored", r.Ignored.Reason
	}

	return []string{
		r.App, r.ID, cmp.Or(r.Severity, "unknown"), strconv.FormatBool(r.Exploited), strconv.FormatBool(s.urgent(r)),
		r.Package, r.Version, r.FixedIn, r.Image, r.FirstSeen.Format(time.DateOnly), status, reason, r.URL,
	}
}
