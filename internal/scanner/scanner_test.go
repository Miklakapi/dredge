package scanner

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fake puts a script in place of a scanner.
func fake(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func scanners(t *testing.T, syft, grype string) {
	t.Helper()
	dir := t.TempDir()
	fake(t, dir, "syft", syft)
	fake(t, dir, "grype", grype)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// The last argument of syft is "syft-json=<file>".
const writesSBOM = `for last; do :; done
echo '{"artifacts": [{}, {}]}' > "${last#syft-json=}"`

func TestScan(t *testing.T) {
	scanners(t, writesSBOM, `cat <<'JSON'
{"matches": [
  {"vulnerability": {"id": "CVE-2", "severity": "High", "dataSource": "https://example.org/2",
    "fix": {"state": "fixed", "versions": ["1.30.7", "1.31.9"]}, "knownExploited": [{}]},
   "artifact": {"name": "nginx", "version": "1.31.8"}},
  {"vulnerability": {"id": "GHSA-x", "severity": "Low", "fix": {"state": "not-fixed", "versions": []}},
   "relatedVulnerabilities": [{"id": "CVE-1"}], "artifact": {"name": "tar", "version": "6.0.0"}},
  {"vulnerability": {"id": "CVE-1", "severity": "Low", "fix": {"state": "not-fixed"}},
   "artifact": {"name": "tar", "version": "6.0.0"}}
]}
JSON`)

	report, err := New("/var/run/docker.sock").Scan(t.Context(), "sha256:abc")
	if err != nil {
		t.Fatal(err)
	}

	want := []Finding{
		{ID: "CVE-1", Severity: "low", Package: "tar", Version: "6.0.0"},
		{ID: "CVE-2", Severity: "high", Package: "nginx", Version: "1.31.8", FixedIn: "1.30.7, 1.31.9", Exploited: true, URL: "https://example.org/2"},
	}
	if report.Packages != 2 || !slices.Equal(report.Findings, want) {
		t.Errorf("report = %+v", report)
	}
}

func TestScannerFailureIsNotACleanImage(t *testing.T) {
	scanners(t, writesSBOM, `echo "database is too old" >&2; exit 1`)

	_, err := New("/var/run/docker.sock").Scan(t.Context(), "sha256:abc")
	if err == nil || !strings.Contains(err.Error(), "database is too old") {
		t.Errorf("error = %v", err)
	}
}
