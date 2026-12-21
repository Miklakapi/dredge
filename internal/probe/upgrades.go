package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// Upgrade is an installed package with a newer version in the repositories.
type Upgrade struct {
	Name     string `json:"name"`
	From     string `json:"from"`
	To       string `json:"to"`
	Security bool   `json:"security"`
}

type Upgrader struct {
	Apt     string // Path of apt-get.
	Version string // Of the probe.
}

// A line of a simulated upgrade, e.g.
//
//	Inst libssl3 [3.0.1-1] (3.0.2-1 Debian-Security:13/stable-security, Debian:13.1/stable [arm64])
//
// A package that is installed anew has no old version, and is not an upgrade.
var simulated = regexp.MustCompile(`^Inst (\S+) \[([^\]]+)\] \((\S+) ([^)]*?)(?: \[[^\]]+\])?\)`)

// List writes the version of the probe, then the packages with a newer version as JSON.
// It simulates the upgrade with the lists of packages that the system has, so it changes nothing.
func (u Upgrader) List(ctx context.Context, output io.Writer) error {
	upgrades, err := u.upgrades(ctx)
	if err != nil {
		return err
	}

	encoded, err := json.Marshal(upgrades)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(output, "%s%s\n%s\n", VersionPrefix, u.Version, encoded)
	return err
}

func (u Upgrader) upgrades(ctx context.Context) ([]Upgrade, error) {
	cmd := exec.CommandContext(ctx, u.Apt, "--simulate", "dist-upgrade")
	cmd.Env = append(os.Environ(), "LC_ALL=C")

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("apt-get: %w", err)
	}

	return parseUpgrades(string(output)), nil
}

func parseUpgrades(output string) []Upgrade {
	upgrades := []Upgrade{}
	for line := range strings.Lines(output) {
		if found := simulated.FindStringSubmatch(line); found != nil {
			upgrades = append(upgrades, Upgrade{
				Name:     found[1],
				From:     found[2],
				To:       found[3],
				Security: strings.Contains(found[4], "-security"),
			})
		}
	}

	return upgrades
}
