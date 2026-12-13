package job

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

var severities = []string{"low", "medium", "high", "critical"}

// alert logs one warning about the urgent findings that nobody was told about yet.
// They stay pending until Loki takes it, so the next scan adds them to its own.
func (j Job) alert(now time.Time) error {
	records, err := j.Store.Findings(now)
	if err != nil {
		return err
	}

	pending := slices.DeleteFunc(records, func(r store.Record) bool {
		return r.Alerted || r.Ignored != nil || !Urgent(r, j.MinSeverity)
	})
	if len(pending) == 0 {
		return nil
	}

	total, exploited, apps := summarize(pending)
	err = warn("new vulnerabilities",
		slog.Int("count", total), slog.Int("exploited", exploited), slog.String("apps", strings.Join(apps, ",")))
	if err != nil {
		slog.Error("alert not delivered, the next scan repeats it", "error", err)
		return nil
	}

	return j.Store.MarkAlerted(pending)
}

// warn is slog.Warn that also tells whether the line was delivered.
func warn(message string, attrs ...slog.Attr) error {
	record := slog.NewRecord(time.Now(), slog.LevelWarn, message, 0)
	record.AddAttrs(attrs...)

	return slog.Default().Handler().Handle(context.Background(), record)
}

// Urgent tells whether a finding is worth an alert.
// An exploited vulnerability is, even without a fix.
func Urgent(r store.Record, minSeverity string) bool {
	severe := slices.Index(severities, r.Severity) >= slices.Index(severities, minSeverity)
	return r.Exploited || (severe && r.FixedIn != "")
}

// A CVE of an app counts once, however many packages it is in.
func summarize(records []store.Record) (total, exploited int, apps []string) {
	type vulnerability struct{ app, cve string }
	seen := map[vulnerability]bool{}

	for _, r := range records {
		id := vulnerability{r.App, r.ID}
		seen[id] = seen[id] || r.Exploited
		apps = append(apps, r.App)
	}

	for _, isExploited := range seen {
		if isExploited {
			exploited++
		}
	}

	slices.Sort(apps)
	return len(seen), exploited, slices.Compact(apps)
}
