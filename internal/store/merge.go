package store

import (
	"slices"
	"strings"

	"github.com/Miklakapi/dredge/internal/scanner"
)

// An app can have a package more than once, in one image or in many. One row keeps
// all the images, versions and fixes, and the worst of the rest.
func merge(found []Found) []Found {
	var merged []Found
	index := map[key]int{}

	for _, f := range found {
		i, ok := index[key{f.ID, f.Package}]
		if !ok {
			index[key{f.ID, f.Package}] = len(merged)
			merged = append(merged, f)
			continue
		}

		row := &merged[i]
		row.Image = union(row.Image, f.Image)
		row.Version = union(row.Version, f.Version)
		row.FixedIn = union(row.FixedIn, f.FixedIn)
		row.Severity = worse(row.Severity, f.Severity)
		row.Exploited = row.Exploited || f.Exploited
	}

	return merged
}

// union of two comma separated lists, without repeats.
func union(a, b string) string {
	var all []string
	for _, value := range strings.Split(a+", "+b, ", ") {
		if value != "" && !slices.Contains(all, value) {
			all = append(all, value)
		}
	}

	return strings.Join(all, ", ")
}

func worse(a, b string) string {
	if slices.Index(scanner.Severities, b) > slices.Index(scanner.Severities, a) {
		return b
	}
	return a
}
