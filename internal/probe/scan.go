package probe

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Directories without installed software, or with software which is scanned elsewhere.
var excluded = []string{
	"proc", "sys", "dev", "run", "tmp", "var/tmp", "var/lib/docker", "mnt", "media", "home", "root",
}

type Scanner struct {
	Syft   string // Path of the program.
	Kernel string // Path of the file with the release of the running kernel.
}

// Scan writes what dredge checks: the running kernel and the list of installed packages.
func (s Scanner) Scan(ctx context.Context, output, problems io.Writer) error {
	release, err := os.ReadFile(s.Kernel)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(output, "%s%s\n", KernelPrefix, strings.TrimSpace(string(release))); err != nil {
		return err
	}

	// A directory is scanned like an image, for what is installed and not what a project declares.
	// Kernel files are skipped, their packages tell the version already.
	args := []string{
		"dir:/",
		"--override-default-catalogers", "image",
		"--select-catalogers", "-linux-kernel-cataloger",
		"--output", "syft-json",
		"--quiet",
	}
	for _, dir := range excluded {
		args = append(args, "--exclude", "./"+dir+"/**")
	}

	cmd := exec.CommandContext(ctx, s.Syft, args...)
	cmd.Env = append(os.Environ(), "SYFT_CHECK_FOR_APP_UPDATE=false")
	cmd.Stdout, cmd.Stderr = output, problems

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("syft: %w", err)
	}

	return nil
}
