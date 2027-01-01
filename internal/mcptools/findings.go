package mcptools

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

type findingsInput struct {
	Query     string   `json:"query,omitempty" jsonschema:"part of an app, image, package, CVE ID or ignore reason. Searches every status unless status is set"`
	App       string   `json:"app,omitempty" jsonschema:"exact name. The only way to see an app that is not running"`
	Only      string   `json:"only,omitempty" jsonschema:"apps, servers or repositories"`
	Exclude   []string `json:"exclude,omitempty" jsonschema:"exact names of apps, servers and repositories to leave out"`
	Status    string   `json:"status,omitempty" jsonschema:"urgent, unread, open (not ignored), ignored or all. Default urgent, with query: all"`
	Severity  string   `json:"severity,omitempty" jsonschema:"lowest to show: low, medium, high or critical"`
	Exploited bool     `json:"exploited,omitempty" jsonschema:"only actively exploited"`
	Fix       string   `json:"fix,omitempty" jsonschema:"yes: has a fix, no: has none"`
	Since     string   `json:"since,omitempty" jsonschema:"first seen on this day or later, YYYY-MM-DD"`
	By        string   `json:"by,omitempty" jsonschema:"package (default) or cve"`
	Limit     int      `json:"limit,omitempty" jsonschema:"lines, default 20, at most 100"`
	Offset    int      `json:"offset,omitempty"`
}

func (t tools) findings(in findingsInput) (string, error) {
	in, since, err := normalize(in)
	if err != nil {
		return "", err
	}

	scan, err := t.store.LastScan()
	if err != nil {
		return "", err
	}
	images, err := t.store.Images()
	if err != nil {
		return "", err
	}
	if err := known(in.Exclude, images); err != nil {
		return "", err
	}
	about, err := aboutApp(in.App, images)
	if err != nil {
		return "", err
	}
	servers, err := t.store.Servers()
	if err != nil {
		return "", err
	}
	listed, err := t.listed()
	if err != nil {
		return "", err
	}
	records, err := t.store.Findings(time.Now())
	if err != nil {
		return "", err
	}
	stopped := store.Gone(images, scan.AppsChecked)
	records = slices.DeleteFunc(records, func(r store.Record) bool {
		hidden := stopped[r.App] && in.App == ""
		return hidden || !t.matches(in, r) || r.FirstSeen.Before(since)
	})

	for i, r := range records {
		// These come from inside the images, which anybody may have built.
		for _, field := range []*string{&records[i].ID, &records[i].Package, &records[i].Version, &records[i].FixedIn, &records[i].URL} {
			*field = oneLine(*field)
		}
		if stopped[r.App] {
			records[i].App += " (not running)"
		}
	}

	images = slices.DeleteFunc(images, func(image store.Image) bool { return !in.covers(image.App) })
	servers = slices.DeleteFunc(servers, func(server store.Server) bool { return !in.covers(server.App()) })
	listed = slices.DeleteFunc(listed, func(app string) bool { return !in.covers(app) })
	about += unanswered(images, servers)

	lines := perPackage(records)
	if in.By == "cve" {
		lines = perCVE(records)
	}
	if len(lines) == 0 {
		// The images of a named app are told about above.
		if in.App == "" {
			about += notChecked(images, stopped, listed)
		}
		return about + fmt.Sprintf("Nothing matches with status %s.", in.Status), nil
	}

	return about + page(lines, in.Offset, in.Limit), nil
}

// normalize fills the defaults and rejects what would silently match nothing.
func normalize(in findingsInput) (findingsInput, time.Time, error) {
	in.Severity = strings.ToLower(in.Severity)
	in.By = cmp.Or(strings.ToLower(in.By), "package")
	in.Fix = strings.ToLower(in.Fix)
	in.Only = strings.ToLower(in.Only)

	// A search is for something particular, urgent or not.
	in.Status = strings.ToLower(in.Status)
	if in.Status == "" {
		in.Status = "urgent"
		if in.Query != "" {
			in.Status = "all"
		}
	}

	for _, option := range []struct {
		name, value string
		allowed     []string
	}{
		{"status", in.Status, []string{"urgent", "unread", "open", "ignored", "all"}},
		{"severity", in.Severity, append([]string{""}, scanner.Severities...)},
		{"fix", in.Fix, []string{"", "yes", "no"}},
		{"only", in.Only, []string{"", "apps", "servers", "repositories"}},
		{"by", in.By, []string{"package", "cve"}},
	} {
		if !slices.Contains(option.allowed, option.value) {
			return in, time.Time{}, fmt.Errorf("%s must be one of: %s", option.name, strings.TrimLeft(strings.Join(option.allowed, ", "), ", "))
		}
	}

	var since time.Time
	if in.Since != "" {
		day, err := time.ParseInLocation(time.DateOnly, in.Since, time.Local)
		if err != nil {
			return in, since, fmt.Errorf("since must be YYYY-MM-DD")
		}
		since = day
	}

	return in, since, nil
}

func (t tools) matches(in findingsInput, r store.Record) bool {
	return t.hasStatus(r, in.Status) &&
		contains(in.Query, r) &&
		in.covers(r.App) &&
		(in.Severity == "" || rank(r.Severity) >= rank(in.Severity)) &&
		(!in.Exploited || r.Exploited) &&
		(in.Fix == "" || (in.Fix == "yes") == (r.FixedIn != ""))
}

// covers tells whether the app, server or repository is among the asked ones.
func (in findingsInput) covers(app string) bool {
	return (in.App == "" || strings.EqualFold(app, in.App)) &&
		(in.Only == "" || in.Only == kind(app)) &&
		!named(in.Exclude, app)
}

// kind names the group that the only option picks.
func kind(app string) string {
	switch {
	case store.IsServer(app):
		return "servers"
	case store.IsRepository(app):
		return "repositories"
	}

	return "apps"
}

func (t tools) hasStatus(r store.Record, status string) bool {
	switch status {
	case "urgent":
		return r.Ignored == nil && t.urgent(r)
	case "unread":
		return r.Ignored == nil && !r.Seen
	case "open":
		return r.Ignored == nil
	case "ignored":
		return r.Ignored != nil
	}

	return true
}

func contains(query string, r store.Record) bool {
	reason := ""
	if r.Ignored != nil {
		reason = r.Ignored.Reason
	}

	return strings.Contains(strings.ToLower(strings.Join([]string{r.App, r.Image, r.Package, r.ID, reason}, "\n")), strings.ToLower(query))
}

func named(names []string, app string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, app) })
}

// known rejects a misspelled name, which would silently leave nothing out.
func known(apps []string, images []store.Image) error {
	for _, app := range apps {
		if !slices.ContainsFunc(images, func(image store.Image) bool { return strings.EqualFold(image.App, app) }) {
			return unknownApp(app)
		}
	}

	return nil
}

func unknownApp(name string) error {
	return fmt.Errorf("no app %q, see overview", name)
}

// The digest only takes room.
func withoutDigest(image string) string {
	name, _, _ := strings.Cut(image, "@")
	return name
}

// oneLine keeps a text from posing as more lines of the answer, or filling it.
func oneLine(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > maxText {
		return string(runes[:maxText]) + "…"
	}

	return text
}

// aboutApp names the images of the app that was asked about. It also keeps an empty
// answer from reading as "safe" when an image was not checked.
func aboutApp(app string, images []store.Image) (string, error) {
	if app == "" {
		return "", nil
	}

	var names []string
	var warnings strings.Builder
	for _, image := range images {
		if !strings.EqualFold(image.App, app) {
			continue
		}
		names = append(names, withoutDigest(image.Name))
		if why := image.Problem(); why != "" {
			fmt.Fprintf(&warnings, "NOT checked, do not treat as safe: %s: %s\n", withoutDigest(image.Name), oneLine(why))
		}
	}
	if len(names) == 0 {
		return "", unknownApp(app)
	}

	title := "Images"
	if store.IsRepository(app) {
		title = "Repository"
	}

	return fmt.Sprintf("%s: %s\n%s", title, strings.Join(names, ", "), warnings.String()), nil
}
