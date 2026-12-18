package scanner

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/Miklakapi/dredge/internal/probe"
)

// ScanList checks the package list of a server, which list writes. It is the output of Syft,
// after a line "kernel <uname -r>" when the server tells which kernel is running.
func (s Scanner) ScanList(ctx context.Context, list func(context.Context, io.Writer) error) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, ServerTimeout)
	defer cancel()

	return s.check(ctx, func(sbom string) (naming, error) {
		file, err := os.Create(sbom)
		if err != nil {
			return nil, err
		}
		if err := errors.Join(list(ctx, file), file.Close()); err != nil {
			return nil, err
		}

		return ofServer, prepare(sbom)
	})
}

// prepare leaves in the file what Grype reads.
func prepare(sbom string) error {
	data, err := os.ReadFile(sbom)
	if err != nil {
		return err
	}

	release, data := cutRelease(data)
	data = signedKernel.ReplaceAll(data, []byte("linux"))

	data, err = onlyRunningKernel(data, release)
	if err != nil {
		return err
	}

	return os.WriteFile(sbom, data, 0o600)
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

type listedPackage struct {
	Name, Type string
	Metadata   json.RawMessage
}

// The sources of kernel packages of Debian, Ubuntu and Raspberry Pi OS.
var kernelSource = regexp.MustCompile(`^linux(-(signed|meta|hwe|raspi|nvidia|oem|lowlatency|restricted|aws|azure|gcp|\d)[a-z0-9.+-]*)?$`)

func (p listedPackage) ofKernel() bool {
	// Only Debian packages have a source, which is left out when it is named like the package.
	var metadata struct{ Source string }
	if p.Type == "deb" {
		json.Unmarshal(p.Metadata, &metadata)
	}

	return p.Type == "deb" && kernelSource.MatchString(cmp.Or(metadata.Source, p.Name))
}

// onlyRunningKernel drops all packages of kernels but the image and the modules of the running
// one. A kernel comes in so many packages, each with the same thousands of vulnerabilities,
// that matching them all runs out of memory. The others are only kept to go back to.
// It keeps everything when no package matches the release, e.g. of a kernel built by hand.
func onlyRunningKernel(sbom []byte, release string) ([]byte, error) {
	var document map[string]json.RawMessage
	var artifacts []json.RawMessage
	if err := unmarshalList(sbom, &document); err != nil {
		return nil, err
	}
	if err := unmarshalList(document["artifacts"], &artifacts); err != nil {
		return nil, err
	}
	// A server always has some. Taken for true, it would clear the findings and ignores.
	if len(artifacts) == 0 {
		return nil, errors.New("the server sent no packages")
	}

	packages := make([]listedPackage, len(artifacts))
	for i, artifact := range artifacts {
		if err := unmarshalList(artifact, &packages[i]); err != nil {
			return nil, err
		}
	}

	image := []string{"linux-image-" + release, "linux-image-unsigned-" + release}
	if !slices.ContainsFunc(packages, func(p listedPackage) bool { return slices.Contains(image, p.Name) }) {
		return sbom, nil
	}

	running := append(image, "linux-modules-"+release)
	var kept []json.RawMessage
	for i, p := range packages {
		if !p.ofKernel() || slices.Contains(running, p.Name) {
			kept = append(kept, artifacts[i])
		}
	}

	list, err := json.Marshal(kept)
	if err != nil {
		return nil, err
	}
	document["artifacts"] = list

	return json.Marshal(document)
}

func unmarshalList(data []byte, value any) error {
	if err := json.Unmarshal(data, value); err != nil {
		return fmt.Errorf("syft output: %w", err)
	}

	return nil
}

// A kernel comes in many packages, which would repeat each of its vulnerabilities.
const kernel = "linux-kernel"

// ofServer names all packages of the kernel as one.
func ofServer(match grypeMatch) string {
	upstreams := match.Artifact.Upstreams
	if len(upstreams) == 0 || !kernelSource.MatchString(upstreams[0].Name) {
		return match.Artifact.Name
	}

	return kernel
}
