package scanner

import (
	"context"
	"encoding/json"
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

func TestOnlyTheRunningKernelIsMatched(t *testing.T) {
	deb := func(name, source string) string {
		return `{"name": "` + name + `", "type": "deb", "metadata": {"source": "` + source + `"}}`
	}
	artifacts := `{"artifacts": [` + strings.Join([]string{
		deb("linux-image-7.0.0-48-generic", "linux-signed"),
		deb("linux-modules-7.0.0-48-generic", "linux"),
		deb("linux-headers-7.0.0-48", "linux"),
		deb("linux-libc-dev", "linux"),
		deb("linux-modules-6.8.0-151-generic", "linux"),
		deb("linux-firmware", ""),
		deb("tar", ""),
		`{"name": "linux", "type": "python", "metadata": {"source": 1}}`,
	}, ",") + `]}`

	kept := func(kernelLine string) []string {
		sbom := filepath.Join(t.TempDir(), "sbom.json")
		if err := os.WriteFile(sbom, []byte(kernelLine+artifacts), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := prepare(sbom); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(sbom)
		if err != nil {
			t.Fatal(err)
		}
		var listed struct{ Artifacts []listedPackage }
		if err := json.Unmarshal(data, &listed); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, p := range listed.Artifacts {
			names = append(names, p.Name)
		}
		return names
	}

	want := []string{"linux-image-7.0.0-48-generic", "linux-modules-7.0.0-48-generic", "linux-firmware", "tar", "linux"}
	if names := kept("kernel 7.0.0-48-generic\n"); !slices.Equal(names, want) {
		t.Errorf("running kernel known: %q", names)
	}
	// Without knowing which one runs, nothing is hidden.
	for _, line := range []string{"", "kernel 7.1.0-built-by-hand\n"} {
		if names := kept(line); len(names) != 8 {
			t.Errorf("after %q: %q", line, names)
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
