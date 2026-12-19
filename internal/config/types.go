package config

import (
	"github.com/Miklakapi/dredge/internal/influx"
	"github.com/Miklakapi/lokislog"
	"github.com/Miklakapi/weblogin"
)

type Config struct {
	Schedule     string      `yaml:"schedule"`      // HH:MM of the daily scan. Default 12:00.
	DockerSocket string      `yaml:"docker_socket"` // Default /var/run/docker.sock.
	Database     string      `yaml:"database"`      // SQLite file. Default /data/dredge.db.
	Web          WebConfig   `yaml:"web"`
	Alert        AlertConfig `yaml:"alert"`
	Log          LogConfig   `yaml:"log"`

	InfluxDB *influx.Config `yaml:"influxdb"` // Missing means no history of the counts.
}

type WebConfig struct {
	Listen   string          `yaml:"listen"`    // Default :8080.
	Login    weblogin.Config `yaml:",inline"`   // login_attempts, block_for and trusted_proxies.
	MCPToken string          `yaml:"mcp_token"` // Missing means no MCP.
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
