package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/Miklakapi/dredge/internal/probe"
)

// ScanList checks the package list of a server, which list writes. It is the output of Syft,
// after a line "kernel <uname -r>" when the server tells which kernel is running.
func (s Scanner) ScanList(ctx context.Context, list func(context.Context, io.Writer) error) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, serverTimeout)
	defer cancel()

	return s.check(ctx, func(sbom string) (naming, error) {
		file, err := os.Create(sbom)
		if err != nil {
			return nil, err
		}
		if err := errors.Join(list(ctx, file), file.Close()); err != nil {
			return nil, err
		}

		return prepare(sbom)
	})
}

// prepare leaves in the file what Grype reads, and tells how to name what it finds there.
func prepare(sbom string) (naming, error) {
	data, err := os.ReadFile(sbom)
	if err != nil {
		return nil, err
	}

	release, data := cutRelease(data)
	data = signedKernel.ReplaceAll(data, []byte("linux"))
	if err := os.WriteFile(sbom, data, 0o600); err != nil {
		return nil, err
	}

	packages, err := listPackages(data)
	if err != nil {
		return nil, err
	}
	// A server always has some. Taken for true, it would clear the findings and ignores.
	if len(packages) == 0 {
		return nil, errors.New("the server sent no packages")
	}

	return ofServer(runningKernel(packages, release)), nil
}

func cutRelease(data []byte) (string, []byte) {
	line, rest, _ := bytes.Cut(data, []byte("\n"))
	release, found := strings.CutPrefix(string(line), probe.KernelPrefix)
	if !found {
		return "", data
	}

	return strings.TrimSpace(release), rest
}

// Debian signs its kernel in a source package of another name, but lists the vulnerabilities
// under linux, so Grype would find none.
var signedKernel = regexp.MustCompile(`\blinux-signed-(amd64|arm64)\b`)

type listedPackage struct{ Name, Version string }

func listPackages(sbom []byte) ([]listedPackage, error) {
	var listed struct{ Artifacts []listedPackage }
	if err := json.Unmarshal(sbom, &listed); err != nil {
		return nil, fmt.Errorf("syft output: %w", err)
	}

	return listed.Artifacts, nil
}

// runningKernel returns the package version of the running kernel, or nothing when
// no package matches it, e.g. a kernel built by hand.
func runningKernel(packages []listedPackage, release string) string {
	for _, p := range packages {
		if p.Name == "linux-image-"+release || p.Name == "linux-image-unsigned-"+release {
			return p.Version
		}
	}

	return ""
}

// The sources of kernel packages of Debian, Ubuntu and Raspberry Pi OS.
var kernelSource = regexp.MustCompile(`^linux(-(signed|meta|hwe|raspi|nvidia|oem|lowlatency|restricted|aws|azure|gcp|\d)[a-z0-9.+-]*)?$`)

// A kernel comes in many packages, which would repeat each of its vulnerabilities.
const kernel = "linux-kernel"

// ofServer names the packages of the running kernel as one and leaves out the other
// kernels, which are only kept to go back to. Not knowing the running one, it keeps all.
func ofServer(running string) naming {
	return func(match grypeMatch) string {
		upstreams := match.Artifact.Upstreams
		if len(upstreams) == 0 || !kernelSource.MatchString(upstreams[0].Name) {
			return match.Artifact.Name
		}

		// Extra modules add to the version, e.g. 7.0.0-48.48+1.
		version := match.Artifact.Version
		if running != "" && version != running && !strings.HasPrefix(version, running+"+") {
			return ""
		}

		return kernel
	}
}
