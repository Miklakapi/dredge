package mcptools

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/probe"
	"github.com/Miklakapi/dredge/internal/store"
)

type updatesInput struct {
	Server string `json:"server,omitempty" jsonschema:"name of a server, to list all its packages"`
	Limit  int    `json:"limit,omitempty" jsonschema:"packages of the server, default 20, at most 100"`
	Offset int    `json:"offset,omitempty"`
}

// updates tells which running images have a newer version, as the page of updates does.
func (t tools) updates(in updatesInput) (string, error) {
	versions, err := t.store.AllVersions()
	if err != nil {
		return "", err
	}
	servers, err := t.store.AllServerUpdates()
	if err != nil {
		return "", err
	}
	if in.Server != "" {
		return allPackages(in, servers)
	}
	repositories, err := t.store.AllRepositoryUpdates()
	if err != nil {
		return "", err
	}
	if len(versions) == 0 && len(servers) == 0 && len(repositories) == 0 {
		return "No look for newer versions finished yet, so nothing is known.", nil
	}

	images, err := t.store.Images()
	if err != nil {
		return "", err
	}
	scan, err := t.store.LastScan()
	if err != nil {
		return "", err
	}
	stopped := store.Gone(images, scan.AppsChecked)

	var newer, floating, unchecked []string
	current := 0
	var checked time.Time

	for _, image := range images {
		v, known := versions[image.Name]
		if !known || stopped[image.App] {
			continue
		}
		checked = latest(checked, v.Checked)

		name := image.App + " " + oneLine(withoutDigest(image.Name))
		switch {
		case v.Floating:
			floating = append(floating, name+running(v.Version))
		case v.HasUpdate():
			newer = append(newer, name+": "+newerVersions(v))
		case v.Problem != "":
			unchecked = append(unchecked, name+" ("+oneLine(v.Problem)+")")
		default:
			current++
		}
	}

	for _, u := range repositories {
		checked = latest(checked, u.Checked)
	}

	var text strings.Builder
	fmt.Fprintf(&text, "Newer versions looked for %s; %d images are up to date.\n", checked.Format("2006-01-02 15:04"), current)
	if len(newer) > 0 {
		text.WriteString("app image: newer versions (patch keeps the major and minor version, minor the major one)\n")
		text.WriteString(strings.Join(newer, "\n") + "\n")
	}
	if len(floating) > 0 {
		fmt.Fprintf(&text, "Tag holds no version, so updates cannot be seen. Pin one: %s\n", strings.Join(floating, ", "))
	}
	if len(unchecked) > 0 {
		fmt.Fprintf(&text, "NOT checked: %s\n", strings.Join(unchecked, ", "))
	}
	text.WriteString(serverUpdates(servers))
	text.WriteString(repositoryUpdates(repositories))

	return text.String(), nil
}

// repositoryUpdates tells which direct dependencies of the repositories have a newer version.
func repositoryUpdates(repositories map[string]store.RepositoryUpdates) string {
	var pending, unchecked []string
	current := 0

	for _, name := range slices.Sorted(maps.Keys(repositories)) {
		u := repositories[name]
		for _, p := range u.Packages {
			pending = append(pending, fmt.Sprintf("%s %s %s: %s", store.Repository{Name: name}.App(), oneLine(p.Name),
				oneLine(p.Current), newerVersions(store.Versions{Newer: p.Newer})))
		}
		switch {
		case u.Problem != "":
			unchecked = append(unchecked, name+" ("+oneLine(u.Problem)+")")
		case len(u.Packages) == 0:
			current++
		}
	}

	var text strings.Builder
	if len(pending) > 0 {
		text.WriteString("repository dependency current: newer versions (only direct dependencies)\n")
		text.WriteString(strings.Join(pending, "\n") + "\n")
	}
	if len(unchecked) > 0 {
		fmt.Fprintf(&text, "Repositories NOT fully checked for newer versions: %s\n", strings.Join(unchecked, ", "))
	}
	if current > 0 {
		fmt.Fprintf(&text, "%d repositories have all direct dependencies up to date.\n", current)
	}

	return text.String()
}

// serverUpdates tells which servers have packages with a newer version. The security updates
// install themselves at night, the others wait for the owner.
func serverUpdates(servers map[string]store.ServerUpdates) string {
	var pending, unchecked []string
	current := 0

	for _, name := range slices.Sorted(maps.Keys(servers)) {
		u := servers[name]
		switch {
		case len(u.Packages) > 0:
			pending = append(pending, fmt.Sprintf("%s: %d packages, %d security%s: %s", oneLine(name), len(u.Packages), u.Security(), stale(u), packageNames(u.Packages)))
		case u.Problem != "":
			unchecked = append(unchecked, name+" ("+oneLine(u.Problem)+")")
		default:
			current++
		}
	}

	var text strings.Builder
	if len(pending) > 0 {
		text.WriteString("Servers with packages that have a newer version (a security update installs itself at night, the others wait):\n")
		text.WriteString(strings.Join(pending, "\n") + "\n")
	}
	if len(unchecked) > 0 {
		fmt.Fprintf(&text, "Servers NOT checked for packages: %s\n", strings.Join(unchecked, ", "))
	}
	if current > 0 {
		fmt.Fprintf(&text, "%d servers have all packages up to date.\n", current)
	}

	return text.String()
}

// allPackages lists what one server waits for, a package per line.
func allPackages(in updatesInput, servers map[string]store.ServerUpdates) (string, error) {
	name := strings.TrimPrefix(in.Server, store.Server{}.App())
	u, known := servers[name]
	if !known {
		return "", fmt.Errorf("nothing is known about the packages of the server %q", name)
	}
	if len(u.Packages) == 0 {
		if u.Problem != "" {
			return "NOT checked: " + oneLine(u.Problem), nil
		}
		return "All packages are up to date.", nil
	}

	var lines []string
	for _, p := range securityFirst(u.Packages) {
		line := upgrade(p)
		if p.Security {
			line += " (security)"
		}
		lines = append(lines, line)
	}

	return fmt.Sprintf("%s: %d packages%s\n%s", oneLine(name), len(lines), stale(u), page(lines, in.Offset, in.Limit)), nil
}

// stale dates a list that the server has not renewed.
func stale(u store.ServerUpdates) string {
	if u.Problem == "" {
		return ""
	}

	return fmt.Sprintf(" (as of %s, then: %s)", u.Checked.Format(time.DateOnly), oneLine(u.Problem))
}

const namesListed = 15

// packageNames lists the security updates first, and not more than namesListed.
func packageNames(packages []probe.Upgrade) string {
	sorted := securityFirst(packages)

	var names []string
	for _, p := range sorted[:min(len(sorted), namesListed)] {
		names = append(names, upgrade(p))
	}
	if more := len(sorted) - namesListed; more > 0 {
		names = append(names, fmt.Sprintf("and %d more (ask with server)", more))
	}

	return strings.Join(names, ", ")
}

func securityFirst(packages []probe.Upgrade) []probe.Upgrade {
	return slices.SortedStableFunc(slices.Values(packages), func(a, b probe.Upgrade) int {
		return cmp.Compare(boolToInt(b.Security), boolToInt(a.Security))
	})
}

func upgrade(p probe.Upgrade) string {
	return oneLine(p.Name) + " " + oneLine(p.From) + " -> " + oneLine(p.To)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}

	return 0
}

func running(version string) string {
	if version == "" {
		return ""
	}

	return " (runs " + oneLine(version) + ")"
}

// newerVersions names each version once, in the narrowest scope that has it.
func newerVersions(v store.Versions) string {
	var found []string
	if v.Patch != "" {
		found = append(found, "patch "+oneLine(v.Patch))
	}
	if v.Minor != "" && v.Minor != v.Patch {
		found = append(found, "minor "+oneLine(v.Minor))
	}
	if v.Major != "" && v.Major != v.Minor {
		found = append(found, "major "+oneLine(v.Major))
	}

	text := strings.Join(found, ", ")
	if strings.HasPrefix(v.Source, "https://") || strings.HasPrefix(v.Source, "http://") {
		text += "; project " + oneLine(v.Source)
	}

	return text
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}

	return a
}
