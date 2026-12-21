package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

type findingsResponse struct {
	LastScan *scanResponse     `json:"lastScan"` // Null before the first one.
	Scanning bool              `json:"scanning"`
	Servers  []serverState     `json:"servers"` // Also the ones that were never scanned.
	Images   []imageResponse   `json:"images"`
	Findings []findingResponse `json:"findings"`
}

type serverState struct {
	App         string `json:"app"` // What its findings and images are kept under.
	Unreachable bool   `json:"unreachable"`
}

type imageResponse struct {
	App      string    `json:"app"`
	Name     string    `json:"name"`
	Packages int       `json:"packages"`
	Failed   bool      `json:"failed"`
	LastSeen time.Time `json:"lastSeen"`
}

type scanResponse struct {
	AppsChecked time.Time `json:"appsChecked"`
	Finished    time.Time `json:"finished"`
	Images      int       `json:"images"`
	Failed      int       `json:"failed"`
}

type findingResponse struct {
	App       string    `json:"app"`
	CVE       string    `json:"cve"`
	Severity  string    `json:"severity"`
	Package   string    `json:"package"`
	Version   string    `json:"version"`
	FixedIn   string    `json:"fixedIn"`
	Image     string    `json:"image"`
	URL       string    `json:"url"`
	Exploited bool      `json:"exploited"`
	Urgent    bool      `json:"urgent"`
	Seen      bool      `json:"seen"`
	FirstSeen time.Time `json:"firstSeen"`

	Ignore *ignoreResponse `json:"ignore"` // Null when it is not ignored.
}

type ignoreResponse struct {
	Reason   string     `json:"reason"`
	Until    *time.Time `json:"until"`
	UntilFix bool       `json:"untilFix"`
}

func (s server) findings(w http.ResponseWriter, _ *http.Request) {
	response, err := s.load()
	if err != nil {
		slog.Error("page not loaded", "error", err)
		http.Error(w, "cannot read the database", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// It fails only when the browser is gone.
	_ = json.NewEncoder(w).Encode(response)
}

func (s server) load() (findingsResponse, error) {
	response := findingsResponse{Scanning: s.scans.Running(), Servers: []serverState{}, Images: []imageResponse{}, Findings: []findingResponse{}}

	scan, err := s.store.LastScan()
	if err != nil {
		return response, err
	}
	if !scan.Finished.IsZero() {
		response.LastScan = new(scanResponse(scan))
	}

	servers, err := s.store.Servers()
	if err != nil {
		return response, err
	}
	for _, server := range servers {
		response.Servers = append(response.Servers, serverState{App: server.App(), Unreachable: server.Unreachable})
	}

	images, err := s.store.Images()
	if err != nil {
		return response, err
	}
	for _, image := range images {
		response.Images = append(response.Images, imageResponse{
			App: image.App, Name: image.Name, Packages: image.Packages, Failed: image.Failed, LastSeen: image.LastSeen,
		})
	}

	records, err := s.store.Findings(time.Now())
	if err != nil {
		return response, err
	}

	for _, r := range records {
		response.Findings = append(response.Findings, findingResponse{
			App:       r.App,
			CVE:       r.ID,
			Severity:  r.Severity,
			Package:   r.Package,
			Version:   r.Version,
			FixedIn:   r.FixedIn,
			Image:     r.Image,
			URL:       r.URL,
			Exploited: r.Exploited,
			Urgent:    s.urgent(r),
			Seen:      r.Seen,
			FirstSeen: r.FirstSeen,
			Ignore:    ignored(r.Ignored),
		})
	}

	return response, nil
}

func ignored(rule *store.Ignore) *ignoreResponse {
	if rule == nil {
		return nil
	}

	response := &ignoreResponse{Reason: rule.Reason, UntilFix: rule.UntilFix}
	if !rule.Until.IsZero() {
		response.Until = &rule.Until
	}

	return response
}
