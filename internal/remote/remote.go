// Package remote runs the scan of a server over SSH.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/probe"
	"golang.org/x/crypto/ssh"
)

const (
	// Reaching the server and logging in. The scan itself is limited by the context.
	connectTimeout = 10 * time.Second
)

// A server which was taken over could send without end and fill the memory.
var (
	maxList     = 256 << 20
	maxUpdates  = 1 << 20
	maxProblems = 64 << 10
)

// The list of packages is short, but an old probe scans the whole server when it is asked for it.
const updatesTimeout = 30 * time.Second

// ErrUnreachable means that the server did not answer, which is normal for one that is switched off.
var ErrUnreachable = errors.New("server unreachable")

// errUnexpectedAnswer is an answer that does not start as asked for.
var errUnexpectedAnswer = errors.New("unexpected answer")

// ErrProbeTooOld means that the probe on the server does not know what it is asked for.
var ErrProbeTooOld = errors.New("dredge-probe on the server is too old, update it")

// Updates are the packages of a server that have a newer version.
type Updates struct {
	Probe    string // The version of the probe that answered.
	Packages []probe.Upgrade
}

type Server struct {
	Address string // host or host:port
	HostKey string // As in authorized_keys. Empty until the first connection.
}

type Client struct {
	key ssh.Signer
}

func New(key ssh.Signer) Client {
	return Client{key: key}
}

// Scan writes the package list of the server to list. It returns the key of the server,
// which has to be passed in from then on, so nothing else can take its place.
func (c Client) Scan(ctx context.Context, server Server, list io.Writer) (string, error) {
	return c.ask(ctx, server, probe.Command, "", list, maxList)
}

// Updates asks which packages of the server have a newer version. It returns the key of the
// server too, like Scan.
func (c Client) Updates(ctx context.Context, server Server) (Updates, string, error) {
	ctx, cancel := context.WithTimeout(ctx, updatesTimeout)
	defer cancel()

	var answer bytes.Buffer
	hostKey, err := c.ask(ctx, server, probe.UpdatesCommand, probe.VersionPrefix, &answer, maxUpdates)
	if errors.Is(err, errUnexpectedAnswer) {
		return Updates{}, hostKey, ErrProbeTooOld
	}
	if err != nil {
		return Updates{}, hostKey, err
	}

	updates, err := parseUpdates(answer.String())
	return updates, hostKey, err
}

// parseUpdates reads the answer of the probe: its version, then the packages as JSON.
func parseUpdates(answer string) (Updates, error) {
	first, rest, _ := strings.Cut(answer, "\n")
	version, found := strings.CutPrefix(first, probe.VersionPrefix)
	if !found || !probe.Supported(version) {
		return Updates{}, ErrProbeTooOld
	}

	updates := Updates{Probe: version}
	if err := json.Unmarshal([]byte(rest), &updates.Packages); err != nil {
		return Updates{}, fmt.Errorf("updates: the answer is not a list of packages: %w", err)
	}

	return updates, nil
}

// ask runs the command on the server. An answer that does not start with the prefix, when there is
// one, is not waited for: a probe that does not know the command scans the whole server instead.
func (c Client) ask(ctx context.Context, server Server, command, prefix string, output io.Writer, limit int) (string, error) {
	dialer := net.Dialer{Timeout: connectTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", WithPort(server.Address))
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()

	client, hostKey, err := c.logIn(conn, server)
	if err != nil {
		return "", err
	}
	defer client.Close()

	return hostKey, run(client, command, prefix, output, limit)
}

func (c Client) logIn(conn net.Conn, server Server) (*ssh.Client, string, error) {
	var presented string

	config := &ssh.ClientConfig{
		User: probe.User,
		Auth: []ssh.AuthMethod{ssh.PublicKeys(c.key)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			presented = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
			if server.HostKey != "" && presented != server.HostKey {
				return errors.New("the server shows a different key than before")
			}
			return nil
		},
	}
	if server.HostKey != "" {
		algorithms, err := algorithmsOf(server.HostKey)
		if err != nil {
			return nil, "", err
		}
		config.HostKeyAlgorithms = algorithms
	}

	conn.SetDeadline(time.Now().Add(connectTimeout))
	defer conn.SetDeadline(time.Time{})

	sshConn, channels, requests, err := ssh.NewClientConn(conn, server.Address, config)
	if err != nil {
		return nil, "", err
	}

	return ssh.NewClient(sshConn, channels, requests), presented, nil
}

func run(client *ssh.Client, command, prefix string, output io.Writer, limit int) error {
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	// Closing the connection stops a server which sends too much.
	tooLong, unexpected := false, false
	var problems bytes.Buffer
	session.Stdout = &capped{
		to:     output,
		left:   limit,
		prefix: prefix,
		over:   func() { tooLong = true; client.Close() },
		wrong:  func() { unexpected = true; client.Close() },
	}
	session.Stderr = &capped{to: &problems, left: maxProblems, over: func() {}}

	err = session.Run(command)
	if unexpected {
		return fmt.Errorf("%s: %w, it does not start with %q", command, errUnexpectedAnswer, prefix)
	}
	if tooLong {
		return fmt.Errorf("%s: the answer is over %s", command, sizeOf(limit))
	}
	if err != nil {
		return fmt.Errorf("%s: %w: %s", command, err, strings.TrimSpace(problems.String()))
	}

	return nil
}

func sizeOf(bytes int) string {
	if bytes >= 1<<20 {
		return fmt.Sprintf("%d MiB", bytes>>20)
	}

	return fmt.Sprintf("%d KiB", bytes>>10)
}

// capped passes on what fits in left bytes, drops the rest and tells about it.
// It also tells when the first bytes are not the start of the prefix, if there is one.
type capped struct {
	to     io.Writer
	left   int
	prefix string
	over   func()
	wrong  func()
}

func (c *capped) Write(data []byte) (int, error) {
	if c.prefix != "" {
		start := min(len(data), len(c.prefix))
		if !strings.HasPrefix(c.prefix, string(data[:start])) {
			c.wrong()
		}
		c.prefix = ""
	}

	fits := min(len(data), c.left)
	c.left -= fits
	if _, err := c.to.Write(data[:fits]); err != nil {
		return 0, err
	}
	if fits < len(data) {
		c.over()
	}

	return len(data), nil
}

// A server has keys of many types, so it is asked for the one that is already known.
func algorithmsOf(hostKey string) ([]string, error) {
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(hostKey))
	if err != nil {
		return nil, fmt.Errorf("host key: %w", err)
	}

	if key.Type() == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}, nil
	}

	return []string{key.Type()}, nil
}

// WithPort adds the port of SSH to an address without one.
func WithPort(address string) string {
	if _, _, err := net.SplitHostPort(address); err != nil {
		return net.JoinHostPort(address, "22")
	}

	return address
}
