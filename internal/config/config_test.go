package config

import (
	"os"
	"path/filepath"
	"testing"
)

func load(t *testing.T, content string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dredge.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestDefaults(t *testing.T) {
	cfg, err := load(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Schedule != "12:00" || cfg.Alert.MinSeverity != "high" || cfg.Log.Level != "info" || cfg.Log.Loki != nil {
		t.Errorf("defaults = %+v", cfg)
	}
}

func TestOnlyANamedFileHasToBeThere(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "dredge.yaml")); err == nil {
		t.Error("a missing file was accepted")
	}
	if _, err := os.Stat(defaultPath); err == nil {
		t.Skip(defaultPath + " exists")
	}
	if _, err := Load(""); err != nil {
		t.Errorf("without a file: %v", err)
	}
}

func TestPackagedConfigIsValid(t *testing.T) {
	if _, err := Load("../../packaging/dredge.yaml"); err != nil {
		t.Fatal(err)
	}
}

func TestValidation(t *testing.T) {
	tests := []struct {
		content string
		valid   bool
	}{
		{"schedule: \"23:30\"\n", true},
		{"schedule: \"24:00\"\n", false},
		{"schedule: noon\n", false},
		{"schedul: \"12:00\"\n", false},
		{"alert:\n  min_severity: Critical\n", true},
		{"alert:\n  min_severity: urgent\n", false},
		{"web:\n  password: b\n", false}, // It is set on the page.
		{"web: {}\n", true},
		{"web:\n  login_attempts: -2\n", false},
		{"web:\n  trusted_proxies: [caddy]\n", false},
		{"log:\n  level: loud\n", false},
		{"log:\n  loki:\n    url: https://loki.example/loki/api/v1/push\n", true},
		{"log:\n  loki:\n    url: loki.example\n", false},
		{"log:\n  loki: {}\n", false},
		{"log:\n  loki:\n    url: https://loki.example\n    timeout: -1s\n", false},
		{"log:\n  loki:\n    url: https://loki.example\n    basic_auth:\n      password: x\n", false},
		{"influxdb:\n  url: https://influx.example\n  org: home\n  bucket: dredge\n  token: x\n", true},
		{"influxdb:\n  url: https://influx.example\n  org: home\n  bucket: dredge\n", false},
		{"influxdb: {}\n", false},
	}

	for _, test := range tests {
		if _, err := load(t, test.content); (err == nil) != test.valid {
			t.Errorf("%q: valid = %v, error: %v", test.content, test.valid, err)
		}
	}
}

func TestLogSurvivesMistakesElsewhere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dredge.yaml")
	content := "schedul: x\nlog:\n  loki:\n    url: https://loki.example\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	log := Log(path)
	if log.Loki == nil || log.Level != "info" {
		t.Errorf("Log() = %+v", log)
	}
}
