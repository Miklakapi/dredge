package store

import (
	"bytes"
	"slices"
	"testing"
)

func TestServers(t *testing.T) {
	db := open(t)

	if err := db.AddServer("gpu", "10.0.0.2"); err != nil {
		t.Fatal(err)
	}
	if db.AddServer("gpu", "10.0.0.3") == nil {
		t.Error("a second server of the same name was added")
	}
	if err := db.TrustHostKey("gpu", "ssh-ed25519 AAAA"); err != nil {
		t.Fatal(err)
	}
	if err := db.MoveServer("gpu", "10.0.0.4"); err != nil {
		t.Fatal(err)
	}

	servers, err := db.Servers()
	if want := []Server{{Name: "gpu", Address: "10.0.0.4"}}; err != nil || !slices.Equal(servers, want) {
		t.Errorf("servers = %+v, error = %v", servers, err)
	}
}

func TestServerIsForgottenOnlyWhenRemoved(t *testing.T) {
	db := open(t)
	gpu := Server{Name: "gpu"}

	if err := db.AddServer(gpu.Name, "10.0.0.2"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Save(gpu.App(), []Found{found("CVE-1", "")}, monday); err != nil {
		t.Fatal(err)
	}
	save(t, db, monday, found("CVE-2", ""))

	if err := db.Prune(tuesday); err != nil {
		t.Fatal(err)
	}
	if list := records(t, db, tuesday); len(list) != 1 || list[0].App != gpu.App() {
		t.Fatalf("after pruning: %+v", list)
	}

	if err := db.RemoveServer("gpu"); err != nil {
		t.Fatal(err)
	}
	if list := records(t, db, tuesday); len(list) != 0 {
		t.Errorf("after removal: %+v", list)
	}
}

func TestSSHKeyIsCreatedOnce(t *testing.T) {
	db := open(t)

	first, err := db.SSHKey()
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.SSHKey()
	if err != nil || !bytes.Equal(first.PublicKey().Marshal(), second.PublicKey().Marshal()) {
		t.Errorf("key changed, error = %v", err)
	}
}
