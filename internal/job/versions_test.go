package job

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/docker"
	"github.com/Miklakapi/dredge/internal/imageref"
	"github.com/Miklakapi/dredge/internal/store"
)

// registry answers from a map of repositories and counts the questions.
type fakeRegistry struct {
	tags  map[string][]string
	down  bool
	asked int
}

func (r *fakeRegistry) Tags(_ context.Context, ref imageref.Ref) ([]string, error) {
	r.asked++
	if r.down {
		return nil, errors.New("unreachable")
	}

	return r.tags[ref.Repository], nil
}

// versionsJob returns the job and what it logs.
func versionsJob(t *testing.T, registry *fakeRegistry) (Job, *bytes.Buffer) {
	t.Helper()

	db, err := store.Open(filepath.Join(t.TempDir(), "dredge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	logs := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return Job{Store: db, Registry: registry}, logs
}

// images are pairs of an image and the app that runs it.
func images(pairs ...string) map[string]watched {
	found := map[string]watched{}
	for i := 0; i < len(pairs); i += 2 {
		found[pairs[i]] = watched{apps: []string{pairs[i+1]}}
	}

	return found
}

func TestNewerVersionIsAnnouncedOnce(t *testing.T) {
	registry := &fakeRegistry{tags: map[string][]string{"grafana/loki": {"3.7.11", "3.7.12", "4.0.0"}}}
	daily, logs := versionsJob(t, registry)
	images := images("grafana/loki:3.7.11", "loki")

	for range 2 {
		if err := daily.checkVersions(t.Context(), images, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	if got := strings.Count(logs.String(), "newer image version"); got != 1 {
		t.Errorf("announced %d times:\n%s", got, logs)
	}
	versions, err := daily.Store.AllVersions()
	if err != nil || versions["grafana/loki:3.7.11"].Patch != "3.7.12" || versions["grafana/loki:3.7.11"].Major != "4.0.0" {
		t.Errorf("versions = %+v, %v", versions, err)
	}

	registry.tags["grafana/loki"] = append(registry.tags["grafana/loki"], "3.7.13")
	if err := daily.checkVersions(t.Context(), images, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(logs.String(), "newer image version"); got != 2 {
		t.Errorf("a newer one is news again, announced %d times", got)
	}
}

func TestTagWithoutVersionIsNotAskedAbout(t *testing.T) {
	registry := &fakeRegistry{}
	daily, logs := versionsJob(t, registry)
	images := images("redis:latest", "a", "redis", "b", "redis@sha256:abc", "c")

	if err := daily.checkVersions(t.Context(), images, time.Now()); err != nil {
		t.Fatal(err)
	}

	if registry.asked != 0 {
		t.Errorf("the registry was asked %d times", registry.asked)
	}
	versions, err := daily.Store.AllVersions()
	if err != nil || !versions["redis:latest"].Floating || versions["redis@sha256:abc"].Problem == "" || versions["redis@sha256:abc"].Floating {
		t.Errorf("versions = %+v, %v", versions, err)
	}
	if !strings.Contains(logs.String(), "holds no version") {
		t.Errorf("logs:\n%s", logs)
	}
}

func TestRegistryThatIsDownKeepsWhatWasFound(t *testing.T) {
	registry := &fakeRegistry{tags: map[string][]string{"library/caddy": {"2.11.9", "2.12.0"}}}
	daily, logs := versionsJob(t, registry)
	images := images("caddy:2.11.9", "proxy")

	for _, down := range []bool{false, true, false} {
		registry.down = down
		if err := daily.checkVersions(t.Context(), images, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	if got := strings.Count(logs.String(), "newer image version"); got != 1 {
		t.Errorf("a registry that came back is no news, announced %d times:\n%s", got, logs)
	}
	versions, err := daily.Store.AllVersions()
	if err != nil || versions["caddy:2.11.9"].Minor != "2.12.0" || versions["caddy:2.11.9"].Problem != "" {
		t.Errorf("versions = %+v, %v", versions, err)
	}
}

func TestWhatTheImageSaysAboutItselfIsKept(t *testing.T) {
	registry := &fakeRegistry{tags: map[string][]string{"library/caddy": {"2.11.9"}}}
	daily, _ := versionsJob(t, registry)
	found := images("caddy:2.11.9", "proxy")
	found["caddy:2.11.9"] = watched{
		apps:    []string{"proxy"},
		details: docker.Details{Source: "https://github.com/caddyserver/caddy", Version: "2.11.9"},
	}

	if err := daily.checkVersions(t.Context(), found, time.Now()); err != nil {
		t.Fatal(err)
	}

	versions, err := daily.Store.AllVersions()
	if err != nil || versions["caddy:2.11.9"].Source != "https://github.com/caddyserver/caddy" || versions["caddy:2.11.9"].Version != "2.11.9" {
		t.Errorf("versions = %+v, %v", versions, err)
	}
}

func TestImageThatIsGoneIsForgotten(t *testing.T) {
	registry := &fakeRegistry{tags: map[string][]string{"library/caddy": {"2.11.9"}}}
	daily, _ := versionsJob(t, registry)

	for _, name := range []string{"caddy:2.11.9", "redis:8"} {
		if err := daily.checkVersions(t.Context(), images(name, "a"), time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	if versions, err := daily.Store.AllVersions(); err != nil || len(versions) != 1 || versions["redis:8"].Image == "" {
		t.Errorf("versions = %+v, %v", versions, err)
	}
}
