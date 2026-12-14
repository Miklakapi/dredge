package probe

import (
	"os"
	"path/filepath"
	"testing"
)

const publicKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAABAgMEBQYHCAkKCwwNDg8QERITFBUWFxgZGhscHR4f"

func keys(t *testing.T, home string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(home, ".ssh", "authorized_keys"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestSetKey(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{publicKey + " old", publicKey + "\n"} {
		if err := SetKey(home, key); err != nil {
			t.Fatal(err)
		}
	}

	want := `restrict,command="/usr/bin/dredge-probe scan" ` + publicKey + " dredge\n"
	if got := keys(t, home); got != want {
		t.Errorf("keys = %q", got)
	}
}

func TestSetKeyRefusesOtherText(t *testing.T) {
	for _, text := range []string{"", "ssh-ed25519", `command="sh" ` + publicKey, publicKey + "\n" + publicKey} {
		if err := SetKey(t.TempDir(), text); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}
