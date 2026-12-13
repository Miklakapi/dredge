package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

type findingsResponse struct {
	LastScan *scanResponse     `json:"lastScan"` // Null before the first one.
	Findings []findingResponse `json:"findings"`
}

type scanResponse struct {
	Finished time.Time `json:"finished"`
	Images   int       `json:"images"`
	Failed   int       `json:"failed"`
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
	Ignored   bool      `json:"ignored"`
	FirstSeen time.Time `json:"firstSeen"`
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
	response := findingsResponse{Findings: []findingResponse{}}

	scan, err := s.store.LastScan()
	if err != nil {
		return response, err
	}
	if !scan.Finished.IsZero() {
		response.LastScan = &scanResponse{Finished: scan.Finished, Images: scan.Images, Failed: scan.Failed}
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
			Ignored:   r.Ignored != nil,
			FirstSeen: r.FirstSeen,
		})
	}

	return response, nil
}
