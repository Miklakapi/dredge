package remote

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func newKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// fakeServer lets in one key and answers every command the same way.
func fakeServer(t *testing.T, allowed ssh.Signer, stdout, stderr string, exit uint32) string {
	t.Helper()

	config := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if !bytes.Equal(key.Marshal(), allowed.PublicKey().Marshal()) {
				return nil, errors.New("unknown key")
			}
			return nil, nil
		},
	}
	config.AddHostKey(newKey(t))

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go answer(conn, config, stdout, stderr, exit)
		}
	}()

	return listener.Addr().String()
}

func answer(conn net.Conn, config *ssh.ServerConfig, stdout, stderr string, exit uint32) {
	defer conn.Close()

	_, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)

	for offered := range channels {
		channel, requests, err := offered.Accept()
		if err != nil {
			return
		}
		for request := range requests {
			request.Reply(true, nil)
			io.WriteString(channel, stdout)
			io.WriteString(channel.Stderr(), stderr)
			channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{exit}))
			channel.Close()
		}
	}
}

func TestScanReturnsListAndHostKey(t *testing.T) {
	key := newKey(t)
	address := fakeServer(t, key, "packages", "", 0)

	var list strings.Builder
	hostKey, err := New(key).Scan(t.Context(), Server{Address: address}, &list)
	if err != nil {
		t.Fatal(err)
	}
	if list.String() != "packages" || !strings.HasPrefix(hostKey, "ssh-ed25519 ") {
		t.Errorf("list = %q, host key = %q", list.String(), hostKey)
	}

	if _, err := New(key).Scan(t.Context(), Server{Address: address, HostKey: hostKey}, io.Discard); err != nil {
		t.Errorf("known server: %v", err)
	}
}

func TestOtherServerAtTheSameAddressIsRefused(t *testing.T) {
	key := newKey(t)
	address := fakeServer(t, key, "packages", "", 0)
	other := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(newKey(t).PublicKey())))

	_, err := New(key).Scan(t.Context(), Server{Address: address, HostKey: other}, io.Discard)
	if err == nil || errors.Is(err, ErrUnreachable) {
		t.Errorf("error = %v", err)
	}
}

func TestFailuresOfAReachableServerAreErrors(t *testing.T) {
	key := newKey(t)

	_, err := New(key).Scan(t.Context(), Server{Address: fakeServer(t, key, "", "no syft", 1)}, io.Discard)
	if err == nil || errors.Is(err, ErrUnreachable) || !strings.Contains(err.Error(), "no syft") {
		t.Errorf("failed scan: %v", err)
	}

	_, err = New(newKey(t)).Scan(t.Context(), Server{Address: fakeServer(t, key, "", "", 0)}, io.Discard)
	if err == nil || errors.Is(err, ErrUnreachable) {
		t.Errorf("refused key: %v", err)
	}
}

func TestSwitchedOffServerIsUnreachable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()

	_, err = New(newKey(t)).Scan(t.Context(), Server{Address: address}, io.Discard)
	if !errors.Is(err, ErrUnreachable) {
		t.Errorf("error = %v", err)
	}
}
