// Package remote runs the scan of a server over SSH.
package remote

import (
	"bytes"
	"context"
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
	maxProblems = 64 << 10
)

// ErrUnreachable means that the server did not answer, which is normal for one that is switched off.
var ErrUnreachable = errors.New("server unreachable")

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

	return hostKey, runScan(client, list)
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

func runScan(client *ssh.Client, list io.Writer) error {
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	// Closing the connection stops a server which sends too much.
	tooLong := false
	var problems bytes.Buffer
	session.Stdout = &capped{to: list, left: maxList, over: func() { tooLong = true; client.Close() }}
	session.Stderr = &capped{to: &problems, left: maxProblems, over: func() {}}

	err = session.Run(probe.Command)
	if tooLong {
		return fmt.Errorf("scan: the package list is over %d MiB", maxList>>20)
	}
	if err != nil {
		return fmt.Errorf("scan: %w: %s", err, strings.TrimSpace(problems.String()))
	}

	return nil
}

// capped passes on what fits in left bytes, drops the rest and tells about it.
type capped struct {
	to   io.Writer
	left int
	over func()
}

func (c *capped) Write(data []byte) (int, error) {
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
