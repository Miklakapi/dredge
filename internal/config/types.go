package config

import (
	"time"

	"github.com/Miklakapi/dredge/internal/influx"
	"github.com/Miklakapi/lokislog"
)

type Config struct {
	Schedule     string      `yaml:"schedule"`      // HH:MM of the daily scan. Default 12:00.
	DockerSocket string      `yaml:"docker_socket"` // Default /var/run/docker.sock.
	Database     string      `yaml:"database"`      // SQLite file. Default /data/dredge.db.
	Web          *WebConfig  `yaml:"web"`           // Missing means no web page.
	Alert        AlertConfig `yaml:"alert"`
	Log          LogConfig   `yaml:"log"`

	InfluxDB *influx.Config `yaml:"influxdb"` // Missing means no history of the counts.
}

type WebConfig struct {
	Listen   string `yaml:"listen"` // Default :8080.
	Username string `yaml:"username"`
	Password string `yaml:"password"`

	LoginAttempts  int           `yaml:"login_attempts"`  // Wrong passwords before a block. Default 5, -1 means no limit.
	BlockFor       time.Duration `yaml:"block_for"`       // Default 1h.
	TrustedProxies []string      `yaml:"trusted_proxies"` // Addresses whose X-Forwarded-For is believed.
	MCPToken       string        `yaml:"mcp_token"`       // Missing means no MCP.
}

// A new finding raises an alert when it has a fix and reaches this severity,
// or when it is actively exploited (CISA KEV).
type AlertConfig struct {
	MinSeverity string `yaml:"min_severity"` // low, medium, high or critical. Default high.
}

// Only Loki is filtered by the level. The container log gets everything.
type LogConfig struct {
	Level string           `yaml:"level"` // debug, info, warn or error. Default info.
	Loki  *lokislog.Config `yaml:"loki"`  // Missing means logs stay in the container.
}
