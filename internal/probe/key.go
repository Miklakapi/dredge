package probe

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
)

// The program the key of dredge runs, whatever the client asks for.
const forcedCommand = "/usr/bin/dredge-probe " + Command

// SetKey lets the key, and only it, into the account with this home, to run the scan.
func SetKey(home, publicKey string) error {
	key, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(publicKey))
	if err != nil || len(options) > 0 || len(rest) > 0 {
		return errors.New("not a public key, copy the command from the settings of dredge")
	}

	line := fmt.Sprintf("restrict,command=%q %s %s\n",
		forcedCommand, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))), User)

	// The files belong to root, so the account cannot let another key in.
	dir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	return replaceFile(filepath.Join(dir, "authorized_keys"), line)
}

// replaceFile swaps the file at once, so it is never half written.
func replaceFile(path, content string) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".new-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	_, writeErr := file.WriteString(content)
	if err := errors.Join(writeErr, file.Chmod(0o644), file.Close()); err != nil {
		return err
	}

	return os.Rename(file.Name(), path)
}
