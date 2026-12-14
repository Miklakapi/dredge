package scanner

import (
	"context"
	"errors"
	"io"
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

func TestScanList(t *testing.T) {
	scanners(t, `exit 1`, `cat "${1#sbom:}" >&2
echo '{"matches": [{"vulnerability": {"id": "CVE-1", "severity": "Low"}, "artifact": {"name": "tar"}}]}'`)

	report, err := New("").ScanList(t.Context(), func(_ context.Context, list io.Writer) error {
		_, err := io.WriteString(list, `{"artifacts": [{}]}`)
		return err
	})
	if err != nil || report.Packages != 1 || len(report.Findings) != 1 {
		t.Errorf("report = %+v, error = %v", report, err)
	}
}

// The job tells a server that is off from a broken one by this error.
func TestScanListKeepsTheErrorOfTheList(t *testing.T) {
	off := errors.New("off")

	_, err := New("").ScanList(t.Context(), func(context.Context, io.Writer) error { return off })
	if !errors.Is(err, off) {
		t.Errorf("error = %v", err)
	}
}

func TestKernelOfAServerIsOnePackage(t *testing.T) {
	match := func(name, version, source string) string {
		return `{"vulnerability": {"id": "CVE-1"}, "artifact": {"name": "` + name + `", "version": "` + version +
			`", "upstreams": [{"name": "` + source + `"}]}}`
	}
	scanners(t, writesSBOM, `echo '{"matches": [`+strings.Join([]string{
		match("linux-image-6.18.60+rpt-rpi-v8", "6.18.60", "linux"),
		match("linux-base-rpi-v8", "6.18.60", "linux"),
		match("linux-image-generic", "6.8.0", "linux-meta"),
		match("linux-firmware", "1.0", "linux-firmware"),
		match("libpam0g", "1.7", "pam"),
	}, ",")+`]}'`)

	report, err := New("").ScanList(t.Context(), func(_ context.Context, list io.Writer) error {
		_, err := io.WriteString(list, `{"artifacts": [{}]}`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, finding := range report.Findings {
		names = append(names, finding.Package+" "+finding.Version)
	}
	want := []string{"libpam0g 1.7", "linux-firmware 1.0", "linux-kernel 6.18.60", "linux-kernel 6.8.0"}
	if !slices.Equal(names, want) {
		t.Errorf("findings = %q", names)
	}
}

func TestSignedKernelOfDebianIsMatched(t *testing.T) {
	scanners(t, `exit 1`, `grep -q '"source": "linux"' "${1#sbom:}" || exit 1; echo '{}'`)

	_, err := New("").ScanList(t.Context(), func(_ context.Context, list io.Writer) error {
		_, err := io.WriteString(list, `{"artifacts": [{"metadata": {"source": "linux-signed-amd64"}}]}`)
		return err
	})
	if err != nil {
		t.Error(err)
	}
}

func TestOnlyTheRunningKernelCounts(t *testing.T) {
	match := func(id, name, version string) string {
		return `{"vulnerability": {"id": "` + id + `"}, "artifact": {"name": "` + name + `", "version": "` + version +
			`", "upstreams": [{"name": "linux"}]}}`
	}
	// Grype fails on the line about the kernel, so it has to be gone.
	scanners(t, `exit 1`, `grep -q '^kernel ' "${1#sbom:}" && exit 1; echo '{"matches": [`+strings.Join([]string{
		match("CVE-1", "linux-modules-7.0.0-48-generic", "7.0.0-48.48"),
		match("CVE-2", "linux-modules-nvidia-7.0.0-48-generic", "7.0.0-48.48+1"),
		match("CVE-3", "linux-modules-6.8.0-151-generic", "6.8.0-151.151"),
	}, ",")+`]}'`)

	scan := func(kernelLine string) []string {
		report, err := New("").ScanList(t.Context(), func(_ context.Context, list io.Writer) error {
			_, err := io.WriteString(list, kernelLine+`{"artifacts": [{"name": "linux-image-7.0.0-48-generic", "version": "7.0.0-48.48"}]}`)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, finding := range report.Findings {
			found = append(found, finding.ID)
		}
		return found
	}

	if found := scan("kernel 7.0.0-48-generic\n"); !slices.Equal(found, []string{"CVE-1", "CVE-2"}) {
		t.Errorf("running kernel known: %v", found)
	}
	// Without knowing which one runs, nothing is hidden.
	for _, line := range []string{"", "kernel 7.1.0-built-by-hand\n"} {
		if found := scan(line); len(found) != 3 {
			t.Errorf("after %q: %v", line, found)
		}
	}
}

func TestEmptyListOfAServerIsNotACleanServer(t *testing.T) {
	scanners(t, `exit 1`, `echo '{}'`)

	_, err := New("").ScanList(t.Context(), func(_ context.Context, list io.Writer) error {
		_, err := io.WriteString(list, `{"artifacts": []}`)
		return err
	})
	if err == nil {
		t.Error("no error")
	}
}
