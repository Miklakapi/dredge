package probe

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseUpgrades(t *testing.T) {
	output := `NOTE: This is only a simulation!
Inst dredge-probe [0.5.1] (1.0.1 dredge:stable [arm64])
Inst libssl3t64 [3.5.1-1] (3.5.2-1 Debian-Security:13/stable-security, Debian:13.1/stable [arm64])
Inst linux-image-6.12.48-arm64 (6.12.48-1 Debian:13.1/stable [arm64])
Inst tzdata [2025a-1] (2025b-1 Debian:13.1/stable [all])
Conf dredge-probe (1.0.1 dredge:stable [arm64])
`
	want := []Upgrade{
		{Name: "dredge-probe", From: "0.5.1", To: "1.0.1"},
		{Name: "libssl3t64", From: "3.5.1-1", To: "3.5.2-1", Security: true},
		{Name: "tzdata", From: "2025a-1", To: "2025b-1"},
	}

	if got := parseUpgrades(output); !reflect.DeepEqual(got, want) {
		t.Errorf("upgrades = %+v", got)
	}
}

func TestNothingToUpgradeIsAnEmptyList(t *testing.T) {
	if got := parseUpgrades("Reading package lists...\n"); got == nil || len(got) != 0 {
		t.Errorf("upgrades = %#v", got)
	}
}

func upgrader(t *testing.T, script string) Upgrader {
	t.Helper()
	apt := filepath.Join(t.TempDir(), "apt-get")
	if err := os.WriteFile(apt, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return Upgrader{Apt: apt, Version: "v1.1.0"}
}

func TestListTellsTheVersionThenTheUpgrades(t *testing.T) {
	var output strings.Builder
	err := upgrader(t, `echo 'Inst tzdata [2025a-1] (2025b-1 Debian:13.1/stable [all])'`).List(t.Context(), &output)
	if err != nil {
		t.Fatal(err)
	}

	want := "probe v1.1.0\n" + `[{"name":"tzdata","from":"2025a-1","to":"2025b-1","security":false}]` + "\n"
	if output.String() != want {
		t.Errorf("output = %q", output.String())
	}
}

func TestListWhenAptFailsWritesNothing(t *testing.T) {
	var output strings.Builder
	if err := upgrader(t, "exit 100").List(t.Context(), &output); err == nil || output.Len() != 0 {
		t.Errorf("error = %v, output = %q", err, output.String())
	}
}
