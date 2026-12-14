package probe

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scanner returns a Scanner with a script in place of Syft.
func scanner(t *testing.T, syft string) Scanner {
	t.Helper()
	dir := t.TempDir()
	s := Scanner{Syft: filepath.Join(dir, "syft"), Kernel: filepath.Join(dir, "osrelease")}
	if err := os.WriteFile(s.Syft, []byte("#!/bin/sh\n"+syft), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Kernel, []byte("6.12.47+rpt-rpi-v8\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestScan(t *testing.T) {
	var output strings.Builder
	if err := scanner(t, `echo '{"artifacts": []}'`).Scan(t.Context(), &output, io.Discard); err != nil {
		t.Fatal(err)
	}

	if want := "kernel 6.12.47+rpt-rpi-v8\n{\"artifacts\": []}\n"; output.String() != want {
		t.Errorf("output = %q", output.String())
	}
}

func TestScanFails(t *testing.T) {
	var problems strings.Builder
	err := scanner(t, "echo 'no space left' >&2; exit 1").Scan(t.Context(), io.Discard, &problems)

	if err == nil || !strings.Contains(problems.String(), "no space left") {
		t.Errorf("error = %v, problems = %q", err, problems.String())
	}
}
