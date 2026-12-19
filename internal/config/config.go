package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const defaultPath = "/etc/dredge.yaml"

// Load reads the file at the path, or at the default one when the path is empty.
func Load(path string) (Config, error) {
	var cfg Config

	data, err := read(path)
	if err != nil {
		return cfg, fmt.Errorf("config: %w", err)
	}

	// Unknown fields are errors, so a typo does not silently fall back to a default.
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("config: %w", err)
	}

	normalize(&cfg)

	if err := validate(cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// Log returns the log settings of the file, or defaults when they are wrong.
// It ignores other mistakes, so that a broken file can still be reported to Loki.
func Log(path string) LogConfig {
	var cfg Config

	data, err := read(path)
	if err == nil {
		_ = yaml.Unmarshal(data, &cfg)
	}

	normalize(&cfg)

	if validateLog(cfg.Log) != nil {
		return LogConfig{Level: "info"}
	}

	return cfg.Log
}

// Only a file that was asked for has to be there, every option has a default.
func read(path string) ([]byte, error) {
	data, err := os.ReadFile(cmp.Or(path, defaultPath))
	if path == "" && errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	return data, err
}

func normalize(cfg *Config) {
	cfg.Schedule = cmp.Or(strings.TrimSpace(cfg.Schedule), "12:00")
	cfg.DockerSocket = cmp.Or(strings.TrimSpace(cfg.DockerSocket), "/var/run/docker.sock")
	cfg.Database = cmp.Or(strings.TrimSpace(cfg.Database), "/data/dredge.db")
	cfg.Alert.MinSeverity = cmp.Or(strings.ToLower(strings.TrimSpace(cfg.Alert.MinSeverity)), "high")

	cfg.Log.Level = cmp.Or(strings.ToLower(strings.TrimSpace(cfg.Log.Level)), "info")

	cfg.Web.Listen = cmp.Or(strings.TrimSpace(cfg.Web.Listen), ":8080")
}

func validate(cfg Config) error {
	if _, err := time.Parse("15:04", cfg.Schedule); err != nil {
		return fmt.Errorf("config: schedule must be HH:MM (got: %q)", cfg.Schedule)
	}

	switch cfg.Alert.MinSeverity {
	case "low", "medium", "high", "critical":
	default:
		return fmt.Errorf("config: alert.min_severity must be one of: low, medium, high, critical (got: %s)", cfg.Alert.MinSeverity)
	}

	if err := validateWeb(cfg.Web); err != nil {
		return err
	}

	if cfg.InfluxDB != nil {
		if err := cfg.InfluxDB.Validate(); err != nil {
			return fmt.Errorf("config: influxdb.%w", err)
		}
	}

	return validateLog(cfg.Log)
}

func validateWeb(web WebConfig) error {
	if err := web.Login.Validate(); err != nil {
		return fmt.Errorf("config: web.%w", err)
	}

	return nil
}

func validateLog(log LogConfig) error {
	switch log.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("config: log.level must be one of: debug, info, warn, error (got: %s)", log.Level)
	}

	if log.Loki != nil {
		if err := log.Loki.Validate(); err != nil {
			return fmt.Errorf("config: log.loki.%w", err)
		}
	}

	return nil
}
