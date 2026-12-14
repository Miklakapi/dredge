package store

import (
	"crypto/ed25519"
	"encoding/pem"

	"golang.org/x/crypto/ssh"
)

// SSHKey logs dredge in to the servers. It is created once and never leaves the database.
func (s Store) SSHKey() (ssh.Signer, error) {
	_, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, err
	}
	fresh, err := ssh.MarshalPrivateKey(private, "dredge")
	if err != nil {
		return nil, err
	}

	if _, err := s.db.Exec(`INSERT OR IGNORE INTO ssh_key VALUES (1, ?)`, pem.EncodeToMemory(fresh)); err != nil {
		return nil, err
	}

	var saved []byte
	if err := s.db.QueryRow(`SELECT private FROM ssh_key`).Scan(&saved); err != nil {
		return nil, err
	}

	return ssh.ParsePrivateKey(saved)
}
