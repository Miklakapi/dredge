// Package probe is the side of the server scan which runs on the scanned server.
package probe

// What dredge and dredge-probe have to agree on.
const (
	// User is the account dredge logs in to.
	User = "dredge"
	// Command scans the server. It is what the key of dredge is forced to run.
	Command = "scan"
	// UpdatesCommand lists the packages with a newer version. The key of dredge asks for it,
	// and the server tells it to the forced command in SSH_ORIGINAL_COMMAND.
	UpdatesCommand = "updates"
	// VersionPrefix starts the first line of the answer to UpdatesCommand: the version of the probe.
	VersionPrefix = "probe "
	// KernelPrefix starts the line with the release of the running kernel, above the package list.
	KernelPrefix = "kernel "
)
