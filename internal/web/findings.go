package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

type findingsResponse struct {
	LastScan       *scanResponse           `json:"lastScan"` // Null before the first one.
	Scanning       bool                    `json:"scanning"`
	UpdatesChecked *time.Time              `json:"updatesChecked"` // Null before the first look.
	Checking       bool                    `json:"checking"`
	Servers        []serverState           `json:"servers"`      // Also the ones that were never scanned.
	Repositories   []repositoryState       `json:"repositories"` // Also the ones that were never scanned.
	Images         []imageResponse         `json:"images"`
	Versions       []versionResponse       `json:"versions"` // Of the images that run, one row per app.
	ServerUpdates  []serverUpdatesResponse `json:"serverUpdates"`
	Findings       []findingResponse       `json:"findings"`

	RepositoryUpdates []repositoryUpdatesResponse `json:"repositoryUpdates"`
}

type repositoryUpdatesResponse struct {
	App      string            `json:"app"`     // As in repositoryState.
	Problem  string            `json:"problem"` // What could not be looked up.
	Packages []upgradeResponse `json:"packages"`
}

type upgradeResponse struct {
	Name    string `json:"name"`
	Current string `json:"current"`
	Patch   string `json:"patch"` // As in versionResponse.
	Minor   string `json:"minor"`
	Major   string `json:"major"`
}

type serverUpdatesResponse struct {
	App      string            `json:"app"` // As in serverState.
	Probe    string            `json:"probe"`
	Problem  string            `json:"problem"` // Why the packages are unknown, or not up to date.
	Packages []packageResponse `json:"packages"`
}

type packageResponse struct {
	Name     string `json:"name"`
	From     string `json:"from"`
	To       string `json:"to"`
	Security bool   `json:"security"`
}

type versionResponse struct {
	App      string `json:"app"`
	Image    string `json:"image"`
	Patch    string `json:"patch"` // The newer versions are empty when there are none.
	Minor    string `json:"minor"`
	Major    string `json:"major"`
	Problem  string `json:"problem"`  // Why the newer versions are unknown.
	Floating bool   `json:"floating"` // The problem is a tag which should not be used.
	Source   string `json:"source"`
	Version  string `json:"version"` // What the image says its version is.
}

type serverState struct {
	App         string `json:"app"` // What its findings and images are kept under.
	Unreachable bool   `json:"unreachable"`
}

type repositoryState struct {
	App string `json:"app"` // What its findings are kept under.
	URL string `json:"url"`
}

type imageResponse struct {
	App      string `json:"app"`
	Name     string `json:"name"`
	Packages int    `json:"packages"`
	Failed   bool   `json:"failed"`
	// What of a repository could not be checked.
	Unchecked string    `json:"unchecked"`
	LastSeen  time.Time `json:"lastSeen"`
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
	response := findingsResponse{
		Scanning:      s.scans.Scanning(),
		Checking:      s.scans.Checking(),
		Servers:       []serverState{},
		Repositories:  []repositoryState{},
		Images:        []imageResponse{},
		Versions:      []versionResponse{},
		ServerUpdates: []serverUpdatesResponse{},
		Findings:      []findingResponse{},

		RepositoryUpdates: []repositoryUpdatesResponse{},
	}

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

	repositories, err := s.store.Repositories()
	if err != nil {
		return response, err
	}
	for _, repository := range repositories {
		response.Repositories = append(response.Repositories, repositoryState{App: repository.App(), URL: repository.URL})
	}

	images, err := s.store.Images()
	if err != nil {
		return response, err
	}
	versions, err := s.store.AllVersions()
	if err != nil {
		return response, err
	}
	for _, image := range images {
		response.Images = append(response.Images, imageResponse{
			App: image.App, Name: image.Name, Packages: image.Packages, Failed: image.Failed, Unchecked: image.Unchecked,
			LastSeen: image.LastSeen,
		})
		if v, known := versions[image.Name]; known {
			response.Versions = append(response.Versions, versionResponse{
				App: image.App, Image: image.Name, Patch: v.Patch, Minor: v.Minor, Major: v.Major,
				Problem: v.Problem, Floating: v.Floating, Source: v.Source, Version: v.Version,
			})
		}
	}
	response.UpdatesChecked = lastChecked(versions)

	serverUpdates, err := s.store.AllServerUpdates()
	if err != nil {
		return response, err
	}
	for _, server := range servers {
		if u, known := serverUpdates[server.Name]; known {
			response.ServerUpdates = append(response.ServerUpdates, serverUpdatesOf(server, u))
			response.UpdatesChecked = later(response.UpdatesChecked, u.Checked)
		}
	}

	repositoryUpdates, err := s.store.AllRepositoryUpdates()
	if err != nil {
		return response, err
	}
	for _, repository := range repositories {
		if u, known := repositoryUpdates[repository.Name]; known {
			response.RepositoryUpdates = append(response.RepositoryUpdates, repositoryUpdatesOf(repository, u))
			response.UpdatesChecked = later(response.UpdatesChecked, u.Checked)
		}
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

func serverUpdatesOf(server store.Server, u store.ServerUpdates) serverUpdatesResponse {
	response := serverUpdatesResponse{App: server.App(), Probe: u.Probe, Problem: u.Problem, Packages: []packageResponse{}}
	for _, p := range u.Packages {
		response.Packages = append(response.Packages, packageResponse(p))
	}

	return response
}

func repositoryUpdatesOf(repository store.Repository, u store.RepositoryUpdates) repositoryUpdatesResponse {
	response := repositoryUpdatesResponse{App: repository.App(), Problem: u.Problem, Packages: []upgradeResponse{}}
	for _, p := range u.Packages {
		response.Packages = append(response.Packages, upgradeResponse{
			Name: p.Name, Current: p.Current, Patch: p.Patch, Minor: p.Minor, Major: p.Major,
		})
	}

	return response
}

// later is the newer of the two times. A zero one is no time.
func later(last *time.Time, t time.Time) *time.Time {
	if t.IsZero() || (last != nil && !t.After(*last)) {
		return last
	}

	return &t
}

// lastChecked is the time of the newest answer of a registry, nil when there is none.
func lastChecked(versions map[string]store.Versions) *time.Time {
	var last time.Time
	for _, v := range versions {
		if v.Checked.After(last) {
			last = v.Checked
		}
	}

	if last.IsZero() {
		return nil
	}
	return &last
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
