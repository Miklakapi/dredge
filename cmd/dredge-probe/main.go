package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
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
	kernel = "/proc/sys/kernel/osrelease"
)

const usage = `Usage: dredge-probe <command>

Commands:
  scan    Print the running kernel and the installed packages, for dredge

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

	if flag.NArg() != 1 || flag.Arg(0) != probe.Command {
		flag.Usage()
		os.Exit(exitUsage)
	}

	if err := scan(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitError)
	}
}

// scan stops Syft when dredge gives up and closes the connection.
func scan() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	return probe.Scanner{Syft: syft, Kernel: kernel}.Scan(ctx, os.Stdout, os.Stderr)
}
