// Package scanner finds the known vulnerabilities with Syft and Grype.
package scanner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A scan that takes longer is stuck.
const (
	timeout = 15 * time.Minute
	// A small server like a Raspberry Pi needs about 10 minutes on its own.
	serverTimeout = 30 * time.Minute
)

type Report struct {
	Packages int // How much Syft recognized. Nothing found in nothing recognized means little.
	Findings []Finding
}

type Scanner struct {
	dockerSocket string
}

func New(dockerSocket string) Scanner {
	return Scanner{dockerSocket: dockerSocket}
}

// UpdateDatabase downloads the newest known vulnerabilities, once for all the images of a run.
func (s Scanner) UpdateDatabase(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	_, err := s.run(ctx, "grype", "db", "update", "--quiet")
	return err
}

// Scan reads the image from the Docker daemon, so it checks exactly what is running.
func (s Scanner) Scan(ctx context.Context, imageID string) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	return s.check(ctx, ownName, func(sbom string) error {
		_, err := s.run(ctx, "syft", "docker:"+imageID, "--quiet", "--output", "syft-json="+sbom)
		return err
	})
}

// ScanList checks a package list that the Syft of another machine makes and list writes.
func (s Scanner) ScanList(ctx context.Context, list func(context.Context, io.Writer) error) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, serverTimeout)
	defer cancel()

	return s.check(ctx, groupKernel, func(sbom string) error {
		file, err := os.Create(sbom)
		if err != nil {
			return err
		}

		if err := errors.Join(list(ctx, file), file.Close()); err != nil {
			return err
		}
		return nameKernelSource(sbom)
	})
}

// Debian signs its kernel in a source package of another name, but lists the vulnerabilities
// under linux, so Grype would find none.
var signedKernel = regexp.MustCompile(`\blinux-signed-(amd64|arm64)\b`)

func nameKernelSource(sbom string) error {
	data, err := os.ReadFile(sbom)
	if err != nil {
		return err
	}

	return os.WriteFile(sbom, signedKernel.ReplaceAll(data, []byte("linux")), 0o600)
}

// check lets list write the packages to a file and matches them with the known vulnerabilities.
func (s Scanner) check(ctx context.Context, name func(grypeMatch) string, list func(sbom string) error) (Report, error) {
	dir, err := os.MkdirTemp("", "dredge-")
	if err != nil {
		return Report{}, err
	}
	defer os.RemoveAll(dir)

	sbom := filepath.Join(dir, "sbom.json")
	if err := list(sbom); err != nil {
		return Report{}, err
	}

	packages, err := countPackages(sbom)
	if err != nil {
		return Report{}, err
	}

	matches, err := s.run(ctx, "grype", "sbom:"+sbom, "--quiet", "--output", "json")
	if err != nil {
		return Report{}, err
	}

	findings, err := parseFindings(matches, name)
	if err != nil {
		return Report{}, err
	}

	return Report{Packages: packages, Findings: findings}, nil
}

func (s Scanner) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(),
		"DOCKER_HOST=unix://"+s.dockerSocket,
		"SYFT_CHECK_FOR_APP_UPDATE=false",
		"GRYPE_CHECK_FOR_APP_UPDATE=false",
		"GRYPE_DB_AUTO_UPDATE=false",
	)

	output, err := cmd.Output()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}

	return output, nil
}

func countPackages(sbom string) (int, error) {
	data, err := os.ReadFile(sbom)
	if err != nil {
		return 0, err
	}

	var listed struct{ Artifacts []struct{} }
	if err := json.Unmarshal(data, &listed); err != nil {
		return 0, fmt.Errorf("syft output: %w", err)
	}

	return len(listed.Artifacts), nil
}
