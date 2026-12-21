package probe

import "testing"

func TestSupported(t *testing.T) {
	for version, want := range map[string]bool{
		"v1.2.0": true, "1.2.0": true, "v1.10.0": true, "v2.0.0": true, "v1.2.0-rc1": true,
		"v1.1.9": false, "v1.0.1": false, "v0.5.1": false,
		"devel": true, "unknown": true, "": true,
	} {
		if got := Supported(version); got != want {
			t.Errorf("Supported(%q) = %v", version, got)
		}
	}
}
