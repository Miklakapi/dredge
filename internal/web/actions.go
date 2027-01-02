package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

type ignoreRequest struct {
	Targets  []store.Vulnerability `json:"targets"` // Rows of the page.
	Reason   string                `json:"reason"`
	Until    string                `json:"until"` // YYYY-MM-DD, the last day of the ignore. Empty means no end.
	UntilFix bool                  `json:"untilFix"`
}

func (s server) scan(w http.ResponseWriter, _ *http.Request) {
	s.scans.RunVulnerabilities()
	w.WriteHeader(http.StatusAccepted)
}

func (s server) checkUpdates(w http.ResponseWriter, _ *http.Request) {
	s.scans.RunUpdates()
	w.WriteHeader(http.StatusAccepted)
}

func (s server) scanServer(w http.ResponseWriter, r *http.Request) {
	s.scans.RunServer(r.PathValue("name"))
	w.WriteHeader(http.StatusAccepted)
}

func (s server) scanRepository(w http.ResponseWriter, r *http.Request) {
	s.scans.RunRepository(r.PathValue("name"))
	w.WriteHeader(http.StatusAccepted)
}

func (s server) checkRepositoryUpdates(w http.ResponseWriter, r *http.Request) {
	s.scans.RunRepositoryUpdates(r.PathValue("name"))
	w.WriteHeader(http.StatusAccepted)
}

func (s server) checkServerUpdates(w http.ResponseWriter, r *http.Request) {
	s.scans.RunServerUpdates(r.PathValue("name"))
	w.WriteHeader(http.StatusAccepted)
}

// read marks findings as seen. The urgent ones will not alert anymore. The others
// still will once they become urgent, e.g. when the awaited fix appears.
func (s server) read(w http.ResponseWriter, r *http.Request) {
	var targets []store.Vulnerability
	if !decode(w, r, &targets) {
		return
	}

	records, err := s.store.Findings(time.Now())
	if err != nil {
		fail(w, "not marked as read", err)
		return
	}

	marked := map[store.Vulnerability]bool{}
	for _, t := range targets {
		marked[t] = true
	}

	seen := slices.DeleteFunc(records, func(r store.Record) bool {
		return !marked[store.Vulnerability{App: r.App, CVE: r.ID}]
	})
	urgent := slices.DeleteFunc(slices.Clone(seen), func(r store.Record) bool { return !s.urgent(r) })

	if err := s.store.MarkSeen(seen); err != nil {
		fail(w, "not marked as read", err)
		return
	}
	if err := s.store.MarkAlerted(urgent); err != nil {
		fail(w, "not marked as read", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s server) ignore(w http.ResponseWriter, r *http.Request) {
	var request ignoreRequest
	if !decode(w, r, &request) {
		return
	}

	rule := store.Ignore{Reason: strings.TrimSpace(request.Reason), UntilFix: request.UntilFix}
	if rule.Reason == "" {
		http.Error(w, "a reason is required", http.StatusBadRequest)
		return
	}
	if request.Until != "" {
		day, err := time.ParseInLocation(time.DateOnly, request.Until, time.Local)
		if err != nil {
			http.Error(w, "invalid date", http.StatusBadRequest)
			return
		}
		rule.Until = day.AddDate(0, 0, 1)
		if rule.Until.Before(time.Now()) {
			http.Error(w, "the date has passed", http.StatusBadRequest)
			return
		}
	}

	if err := s.store.Ignore(rule, request.Targets...); err != nil {
		fail(w, "not ignored", err)
		return
	}
	for _, t := range request.Targets {
		slog.Info("ignored", "app", t.App, "cve", t.CVE, "reason", rule.Reason)
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s server) restore(w http.ResponseWriter, r *http.Request) {
	var targets []store.Vulnerability
	if !decode(w, r, &targets) {
		return
	}

	if err := s.store.Unignore(targets...); err != nil {
		fail(w, "not restored", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func decode(w http.ResponseWriter, r *http.Request, result any) bool {
	// Marking everything as read sends one short entry per row.
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(result)
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
	}

	return err == nil
}
