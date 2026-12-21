package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"os/user"
	"syscall"

	"github.com/Miklakapi/dredge/internal/probe"
	"github.com/Miklakapi/dredge/internal/version"
)

const (
	exitError = 1
	exitUsage = 2
)

const (
	syft   = "/usr/lib/dredge-probe/syft"
	apt    = "/usr/bin/apt-get"
	kernel = "/proc/sys/kernel/osrelease"
)

const usage = `Usage: dredge-probe <command>

Commands:
  set-key <key>    Let dredge in with this public key, run with sudo
  scan             Print the running kernel and the installed packages, for dredge
  updates          Print the version of this program and the packages with a newer version

Flags:
  -v, --version    Show version and exit
`

func main() {
	var showVersion bool
	flag.BoolVar(&showVersion, "version", false, "")
	flag.BoolVar(&showVersion, "v", false, "")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	if showVersion {
		fmt.Println(version.VersionString())
		return
	}

	var err error
	switch command := flag.Arg(0); {
	case command == probe.Command && flag.NArg() == 1:
		err = runAsked(os.Getenv("SSH_ORIGINAL_COMMAND"))
	case command == probe.UpdatesCommand && flag.NArg() == 1:
		err = updates()
	case command == "set-key" && flag.NArg() == 2:
		err = setKey(flag.Arg(1))
	default:
		flag.Usage()
		os.Exit(exitUsage)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitError)
	}
}

func setKey(publicKey string) error {
	account, err := user.Lookup(probe.User)
	if err != nil {
		return err
	}

	err = probe.SetKey(account.HomeDir, publicKey)
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%w, run with sudo", err)
	}
	if err != nil {
		return err
	}

	fmt.Println("dredge may now scan this server")
	return nil
}

// runAsked does what the client of SSH asked for. The key of dredge is forced to run
// the scan, and the server passes on the request. Nothing but these two is allowed.
func runAsked(request string) error {
	switch request {
	case "", probe.Command:
		return scan()
	case probe.UpdatesCommand:
		return updates()
	default:
		return fmt.Errorf("not allowed: %q", request)
	}
}

func updates() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	return probe.Upgrader{Apt: apt, Version: version.VersionString()}.List(ctx, os.Stdout)
}

// scan stops Syft when dredge gives up and closes the connection.
func scan() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	return probe.Scanner{Syft: syft, Kernel: kernel}.Scan(ctx, os.Stdout, os.Stderr)
}
