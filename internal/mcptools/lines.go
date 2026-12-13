package mcptools

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

const (
	defaultLimit = 20
	maxLimit     = 100
	shownValues  = 4 // Of the CVEs and fixes of one package.
	linkedLines  = 3 // Up to this many results get links, more would cost too much.
	maxText      = 200
)

// worst puts the actively exploited first, then by severity.
func worst(a, b store.Record) int {
	exploited := func(r store.Record) int {
		if r.Exploited {
			return 1
		}
		return 0
	}

	return cmp.Or(
		cmp.Compare(exploited(b), exploited(a)),
		cmp.Compare(rank(b.Severity), rank(a.Severity)),
		cmp.Compare(a.App, b.App),
		cmp.Compare(a.ID, b.ID),
	)
}

func perCVE(records []store.Record) []string {
	slices.SortFunc(records, worst)

	var lines []string
	for _, r := range records {
		line := fmt.Sprintf("%s %s %s %s: %s, fix %s, since %s%s",
			r.App, r.Package, r.Version, r.ID, severity(r), cmp.Or(r.FixedIn, "none"), r.FirstSeen.Format(time.DateOnly), ignore(r.Ignored))
		if len(records) <= linkedLines && r.URL != "" {
			line += " " + r.URL
		}
		lines = append(lines, line)
	}

	return lines
}

// perPackage is what there is to update. Ignored CVEs get lines of their own,
// one for each reason.
func perPackage(records []store.Record) []string {
	slices.SortFunc(records, worst)

	type row struct{ app, name, version, ignore string }
	var order []row
	groups := map[row][]store.Record{}
	for _, r := range records {
		key := row{r.App, r.Package, r.Version, ignore(r.Ignored)}
		if groups[key] == nil {
			order = append(order, key)
		}
		groups[key] = append(groups[key], r)
	}

	var lines []string
	for _, key := range order {
		group := groups[key]

		var cves, fixes []string
		for _, r := range group {
			cves = append(cves, r.ID)
			if r.FixedIn != "" && !slices.Contains(fixes, r.FixedIn) {
				fixes = append(fixes, r.FixedIn)
			}
		}

		// The first one is the worst, so it speaks for the package.
		lines = append(lines, fmt.Sprintf("%s %s %s: %s, fix %s; %d CVE: %s%s",
			key.app, key.name, key.version, severity(group[0]), cmp.Or(first(fixes, "; "), "none"), len(cves), first(cves, ", "), key.ignore))
	}

	return lines
}

func severity(r store.Record) string {
	if r.Exploited {
		return r.Severity + " EXPLOITED"
	}
	return r.Severity
}

// ignore tells why and how long, and is empty for what is not ignored.
func ignore(rule *store.Ignore) string {
	if rule == nil {
		return ""
	}

	var ends []string
	if !rule.Until.IsZero() {
		// Until holds the moment after the last day.
		ends = append(ends, "until "+rule.Until.Add(-time.Second).Format(time.DateOnly))
	}
	if rule.UntilFix {
		ends = append(ends, "until a fix")
	}

	return fmt.Sprintf(" [IGNORED %s: %q]", strings.Join(ends, ", "), rule.Reason)
}

func first(values []string, separator string) string {
	if len(values) <= shownValues {
		return strings.Join(values, separator)
	}

	return fmt.Sprintf("%s%s+%d more", strings.Join(values[:shownValues], separator), separator, len(values)-shownValues)
}

func page(lines []string, offset, limit int) string {
	limit = min(cmp.Or(max(limit, 0), defaultLimit), maxLimit)
	from := min(max(offset, 0), len(lines))
	to := min(from+limit, len(lines))

	text := strings.Join(lines[from:to], "\n")
	if from > 0 || to < len(lines) {
		text += fmt.Sprintf("\n%d-%d of %d, use offset for more.", from+1, to, len(lines))
	}

	return text
}
