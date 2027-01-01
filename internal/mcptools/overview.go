package mcptools

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

type overviewInput struct{}

// appCounts counts the urgent CVEs of an app, each once, however many packages it is in.
type appCounts struct {
	name                        string
	urgent, exploited, critical int
}

func (t tools) overview(overviewInput) (string, error) {
	scan, err := t.store.LastScan()
	if err != nil {
		return "", err
	}
	if scan.Finished.IsZero() {
		return "No scan finished yet, so nothing is known.", nil
	}

	images, err := t.store.Images()
	if err != nil {
		return "", err
	}
	records, err := t.store.Findings(time.Now())
	if err != nil {
		return "", err
	}

	stopped := store.Gone(images, scan.AppsChecked)
	running := map[string]bool{}
	blind := map[string]bool{}
	for _, image := range images {
		if stopped[image.App] {
			continue
		}
		running[image.App] = true
		if image.Problem() != "" {
			blind[image.App] = true
		}
	}

	servers, err := t.store.Servers()
	if err != nil {
		return "", err
	}
	listed, err := t.listed()
	if err != nil {
		return "", err
	}
	ignored := map[string]bool{}
	records = slices.DeleteFunc(records, func(r store.Record) bool {
		if r.Ignored != nil {
			ignored[r.App+" "+r.ID] = true
		}
		return r.Ignored != nil
	})

	var urgent []appCounts
	var clean []string
	for _, app := range t.count(slices.Sorted(maps.Keys(running)), records) {
		switch {
		case app.urgent > 0:
			urgent = append(urgent, app)
		case !blind[app.name]:
			clean = append(clean, app.name)
		}
	}

	var text strings.Builder
	fmt.Fprintf(&text, "Last scan %s: %d images, %d failed.\n", scan.Finished.Format("2006-01-02 15:04"), scan.Images, scan.Failed)
	if len(urgent) > 0 {
		text.WriteString("app: urgent CVEs / actively exploited / critical\n")
		for _, app := range urgent {
			fmt.Fprintf(&text, "%s: %d / %d / %d\n", app.name, app.urgent, app.exploited, app.critical)
		}
	}
	if len(clean) > 0 {
		fmt.Fprintf(&text, "Nothing urgent: %s\n", strings.Join(clean, ", "))
	}
	text.WriteString(notChecked(images, stopped, listed))
	text.WriteString(unanswered(images, servers))

	if len(ignored) > 0 {
		fmt.Fprintf(&text, "Ignored CVEs, not counted above: %d (findings with status ignored).\n", len(ignored))
	}

	versions, err := t.store.AllVersions()
	if err != nil {
		return "", err
	}
	if updates := countUpdates(images, stopped, versions); updates > 0 {
		fmt.Fprintf(&text, "Images with a newer version: %d (see the updates tool).\n", updates)
	}
	serverUpdates, err := t.store.AllServerUpdates()
	if err != nil {
		return "", err
	}
	if pending := countServers(serverUpdates); pending > 0 {
		fmt.Fprintf(&text, "Servers with packages that have a newer version: %d (see the updates tool).\n", pending)
	}

	repositoryUpdates, err := t.store.AllRepositoryUpdates()
	if err != nil {
		return "", err
	}
	if pending := countRepositories(repositoryUpdates); pending > 0 {
		fmt.Fprintf(&text, "Repositories with dependencies that have a newer version: %d (see the updates tool).\n", pending)
	}

	return text.String(), nil
}

// listed are the servers and repositories, which are known also before their first scan.
func (t tools) listed() ([]string, error) {
	servers, err := t.store.Servers()
	if err != nil {
		return nil, err
	}
	repositories, err := t.store.Repositories()
	if err != nil {
		return nil, err
	}

	var apps []string
	for _, server := range servers {
		apps = append(apps, server.App())
	}
	for _, repository := range repositories {
		apps = append(apps, repository.App())
	}

	return apps, nil
}

// notChecked names what may be vulnerable although nothing was found in it.
func notChecked(images []store.Image, stopped map[string]bool, listed []string) string {
	var unchecked []string
	scanned := map[string]bool{}
	for _, image := range images {
		scanned[image.App] = true
		if why := image.Problem(); why != "" && !stopped[image.App] {
			unchecked = append(unchecked, fmt.Sprintf("%s (%s: %s)", image.App, withoutDigest(image.Name), oneLine(why)))
		}
	}
	for _, app := range listed {
		if !scanned[app] {
			unchecked = append(unchecked, app+" (not scanned yet)")
		}
	}
	if len(unchecked) == 0 {
		return ""
	}

	return fmt.Sprintf("NOT checked, do not treat as safe: %s\n", strings.Join(unchecked, ", "))
}

// unanswered dates the findings of the servers that did not answer the last scan.
// The image of a server keeps the time of its last package list.
func unanswered(images []store.Image, servers []store.Server) string {
	var old []string
	for _, server := range servers {
		i := slices.IndexFunc(images, func(image store.Image) bool { return image.App == server.App() })
		if server.Unreachable && i >= 0 {
			old = append(old, fmt.Sprintf("%s (%s)", server.App(), images[i].LastSeen.Format(time.DateOnly)))
		}
	}
	if len(old) == 0 {
		return ""
	}

	return fmt.Sprintf("Did not answer, so the findings are from the package list of that day: %s\n", strings.Join(old, ", "))
}

func countServers(updates map[string]store.ServerUpdates) int {
	return len(slices.DeleteFunc(slices.Collect(maps.Values(updates)), func(u store.ServerUpdates) bool { return len(u.Packages) == 0 }))
}

func countRepositories(updates map[string]store.RepositoryUpdates) int {
	return len(slices.DeleteFunc(slices.Collect(maps.Values(updates)), func(u store.RepositoryUpdates) bool { return len(u.Packages) == 0 }))
}

// countUpdates counts an image once for each app that runs it, as the page does.
func countUpdates(images []store.Image, stopped map[string]bool, versions map[string]store.Versions) int {
	count := 0
	for _, image := range images {
		if v := versions[image.Name]; v.HasUpdate() && !v.Floating && !stopped[image.App] {
			count++
		}
	}

	return count
}

// count returns the apps with the most exploited and urgent ones first.
func (t tools) count(apps []string, records []store.Record) []appCounts {
	var counts []appCounts

	for _, name := range apps {
		urgent, exploited, critical := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for _, r := range records {
			if r.App != name || !t.urgent(r) {
				continue
			}
			urgent[r.ID] = true
			if r.Exploited {
				exploited[r.ID] = true
			}
			if r.Severity == "critical" {
				critical[r.ID] = true
			}
		}
		counts = append(counts, appCounts{name, len(urgent), len(exploited), len(critical)})
	}

	slices.SortStableFunc(counts, func(a, b appCounts) int {
		return cmp.Or(cmp.Compare(b.exploited, a.exploited), cmp.Compare(b.urgent, a.urgent))
	})

	return counts
}
