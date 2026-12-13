package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

func Load(path string) (Config, error) {
	var cfg Config

	data, err := os.ReadFile(path)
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

	data, err := os.ReadFile(path)
	if err == nil {
		_ = yaml.Unmarshal(data, &cfg)
	}

	normalize(&cfg)

	if validateLog(cfg.Log) != nil {
		return LogConfig{Level: "info"}
	}

	return cfg.Log
}

func normalize(cfg *Config) {
	cfg.Schedule = cmp.Or(strings.TrimSpace(cfg.Schedule), "12:00")
	cfg.DockerSocket = cmp.Or(strings.TrimSpace(cfg.DockerSocket), "/var/run/docker.sock")
	cfg.Database = cmp.Or(strings.TrimSpace(cfg.Database), "/data/dredge.db")
	cfg.Alert.MinSeverity = cmp.Or(strings.ToLower(strings.TrimSpace(cfg.Alert.MinSeverity)), "high")

	cfg.Log.Level = cmp.Or(strings.ToLower(strings.TrimSpace(cfg.Log.Level)), "info")

	if web := cfg.Web; web != nil {
		web.Listen = cmp.Or(strings.TrimSpace(web.Listen), ":8080")
		web.LoginAttempts = cmp.Or(web.LoginAttempts, 5)
		web.BlockFor = cmp.Or(web.BlockFor, time.Hour)
	}

	if loki := cfg.Log.Loki; loki != nil {
		loki.URL = strings.TrimSpace(loki.URL)
		loki.Timeout = cmp.Or(loki.Timeout, 3*time.Second)
	}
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

	if web := cfg.Web; web != nil && (web.Username == "" || web.Password == "") {
		return errors.New("config: web.username and web.password are required")
	}

	if cfg.Web != nil {
		if err := validateLogin(*cfg.Web); err != nil {
			return err
		}
	}

	return validateLog(cfg.Log)
}

func validateLogin(web WebConfig) error {
	if web.LoginAttempts < -1 {
		return fmt.Errorf("config: web.login_attempts must be positive, or -1 for no limit (got: %d)", web.LoginAttempts)
	}
	if web.BlockFor < 0 {
		return errors.New("config: web.block_for must be positive (e.g. 1h)")
	}

	// Guessing it must be hopeless also without the block.
	if web.MCPToken != "" && len(web.MCPToken) < 32 {
		return errors.New("config: web.mcp_token needs at least 32 characters (e.g. from openssl rand -hex 32)")
	}

	_, err := web.Proxies()
	return err
}

// Proxies are the trusted ones, each given as an address or a network like 172.16.0.0/12.
func (w WebConfig) Proxies() ([]netip.Prefix, error) {
	var proxies []netip.Prefix

	for _, entry := range w.TrustedProxies {
		if address, err := netip.ParseAddr(entry); err == nil {
			proxies = append(proxies, netip.PrefixFrom(address, address.BitLen()))
			continue
		}

		network, err := netip.ParsePrefix(entry)
		if err != nil {
			return nil, fmt.Errorf("config: web.trusted_proxies needs addresses or networks (got: %q)", entry)
		}
		proxies = append(proxies, network)
	}

	return proxies, nil
}

func validateLog(log LogConfig) error {
	switch log.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("config: log.level must be one of: debug, info, warn, error (got: %s)", log.Level)
	}

	loki := log.Loki
	if loki == nil {
		return nil
	}

	if u, err := url.Parse(loki.URL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("config: log.loki.url must be an http or https URL (got: %q)", loki.URL)
	}
	if loki.Timeout < 0 {
		return errors.New("config: log.loki.timeout must be positive (e.g. 3s)")
	}
	if loki.BasicAuth != nil && loki.BasicAuth.Username == "" {
		return errors.New("config: log.loki.basic_auth.username is required")
	}

	return nil
}
