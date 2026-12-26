package cli

import (
	"flag"
	"fmt"
	"strings"
)

type CLI struct {
	ConfigPath string
	Version    bool

	ResetPassword bool
	DisableTOTP   bool
}

func ParseFlags() (CLI, error) {
	var cfg CLI

	flag.StringVar(&cfg.ConfigPath, "config", "", "Path to YAML config file (default /etc/dredge.yaml, if there is one)")
	flag.StringVar(&cfg.ConfigPath, "c", "", "Shorthand for --config")

	flag.BoolVar(&cfg.Version, "version", false, "Show version and exit")
	flag.BoolVar(&cfg.Version, "v", false, "Shorthand for --version")

	flag.BoolVar(&cfg.ResetPassword, "reset-password", false, "Remove the password, so the next visit sets a new one")
	flag.BoolVar(&cfg.DisableTOTP, "disable-totp", false, "Turn the two-step login off, for a lost phone")

	flag.Parse()

	if flag.NArg() > 0 {
		return CLI{}, fmt.Errorf("unexpected argument: %s, see: dredge --help", flag.Arg(0))
	}

	cfg.ConfigPath = strings.TrimSpace(cfg.ConfigPath)

	return cfg, nil
}
