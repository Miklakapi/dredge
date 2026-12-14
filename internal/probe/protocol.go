// Package probe is the side of the server scan which runs on the scanned server.
package probe

// What dredge and dredge-probe have to agree on.
const (
	// User is the account dredge logs in to.
	User = "dredge"
	// Command scans the server. The key of dredge is not allowed to run anything else.
	Command = "scan"
	// KernelPrefix starts the line with the release of the running kernel, above the package list.
	KernelPrefix = "kernel "
)
