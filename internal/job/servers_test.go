package job

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/docker"
	"github.com/Miklakapi/dredge/internal/remote"
	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
)

// fakeServer answers with a list of one package, or fails.
// It tells of the packages in updates, or fails with updatesErr.
type fakeServer struct {
	err        error
	updates    remote.Updates
	updatesErr error
}

func (f *fakeServer) Updates(context.Context, remote.Server) (remote.Updates, string, error) {
	return f.updates, "ssh-ed25519 AAAA", f.updatesErr
}

func (f *fakeServer) Scan(_ context.Context, _ remote.Server, list io.Writer) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	_, err := io.WriteString(list, `{"artifacts": [{}]}`)
	return "ssh-ed25519 AAAA", err
}

// scannersWithOneFinding puts scripts in place of Syft and Grype.
func scannersWithOneFinding(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	scripts := map[string]string{
		"syft":  `for last; do :; done; echo '{"artifacts": [{}]}' > "${last#syft-json=}"`,
		"grype": `echo '{"matches": [{"vulnerability": {"id": "CVE-1"}, "artifact": {"name": "tar"}}]}'`,
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func storeWithServer(t *testing.T) store.Store {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "dredge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.AddServer("pi", "10.0.0.2"); err != nil {
		t.Fatal(err)
	}
	return db
}

// dockerWithOneContainer returns the socket of a Docker that runs one app.
func dockerWithOneContainer(t *testing.T) string {
	t.Helper()
	// The path of a socket has to be short, unlike the ones of t.TempDir.
	dir, err := os.MkdirTemp("", "d")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	socket := filepath.Join(dir, "docker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `[{"Names": ["/proxy"], "Image": "caddy:2", "ImageID": "sha256:abc"}]`)
	}))

	return socket
}

func scanServers(t *testing.T, j Job) error {
	t.Helper()
	lists, stop, err := j.collectLists(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	return j.checkServers(t.Context(), lists)
}

// meetingServers answer only when all of them are asked at once. One of them is broken.
type meetingServers struct{ asked sync.WaitGroup }

func (m *meetingServers) Updates(ctx context.Context, server remote.Server) (remote.Updates, string, error) {
	m.asked.Done()
	m.asked.Wait()
	if server.Address == "10.0.0.3" {
		return remote.Updates{}, "", errors.New("no apt")
	}
	return (&fakeServer{}).Updates(ctx, server)
}

func (m *meetingServers) Scan(ctx context.Context, server remote.Server, list io.Writer) (string, error) {
	m.asked.Done()
	m.asked.Wait()
	if server.Address == "10.0.0.3" {
		return "", errors.New("no syft")
	}
	return (&fakeServer{}).Scan(ctx, server, list)
}

func TestServersAreAskedAtOnceAndFailOnTheirOwn(t *testing.T) {
	scannersWithOneFinding(t)
	db := storeWithServer(t)
	if err := db.AddServer("gpu", "10.0.0.3"); err != nil {
		t.Fatal(err)
	}
	servers := &meetingServers{}
	servers.asked.Add(2)

	if err := scanServers(t, Job{Scanner: scanner.New(""), Store: db, Servers: servers}); err != nil {
		t.Fatal(err)
	}

	if records, err := db.Findings(time.Now()); err != nil || len(records) != 1 || records[0].App != "server:pi" {
		t.Errorf("findings = %+v, %v", records, err)
	}
}

func TestServerRemovedDuringTheScanStaysRemoved(t *testing.T) {
	scannersWithOneFinding(t)
	db := storeWithServer(t)
	j := Job{Scanner: scanner.New(""), Store: db, Servers: &fakeServer{}}

	lists, stop, err := j.collectLists(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if err := db.RemoveServer("pi"); err != nil {
		t.Fatal(err)
	}
	if err := j.checkServers(t.Context(), lists); err != nil {
		t.Fatal(err)
	}

	if records, err := db.Findings(time.Now()); err != nil || len(records) != 0 {
		t.Errorf("findings = %+v, %v", records, err)
	}
}

func TestRunScansAppsAndServers(t *testing.T) {
	scannersWithOneFinding(t)
	db := storeWithServer(t)
	socket := dockerWithOneContainer(t)

	j := Job{Docker: docker.New(socket), Scanner: scanner.New(socket), Servers: &fakeServer{}, Store: db, MinSeverity: "high"}
	if err := j.run(t.Context()); err != nil {
		t.Fatal(err)
	}

	scan, err := db.LastScan()
	if err != nil {
		t.Fatal(err)
	}
	images, err := db.Images()
	if err != nil || len(images) != 2 {
		t.Fatalf("images = %+v, %v", images, err)
	}
	// An older image would mean that its app is gone.
	for _, image := range images {
		if image.LastSeen.Before(scan.AppsChecked) {
			t.Errorf("%s: seen %s, apps checked %s", image.App, image.LastSeen, scan.AppsChecked)
		}
	}
}

func TestScanOfAServer(t *testing.T) {
	scannersWithOneFinding(t)
	db := storeWithServer(t)

	server := &fakeServer{}
	j := Job{Scanner: scanner.New(""), Store: db, Servers: server}

	// What is found stays, when the server is off or broken later.
	for _, step := range []struct {
		err    error
		failed bool
	}{
		{nil, false},
		{remote.ErrUnreachable, false},
		{errors.New("no syft"), true},
	} {
		server.err = step.err
		if err := scanServers(t, j); err != nil {
			t.Fatal(err)
		}

		records, err := db.Findings(time.Now())
		if err != nil || len(records) != 1 || records[0].App != "server:pi" {
			t.Errorf("after %v: findings = %+v, %v", step.err, records, err)
		}
		images, err := db.Images()
		if err != nil || len(images) != 1 || images[0].Failed != step.failed {
			t.Errorf("after %v: images = %+v, %v", step.err, images, err)
		}
		servers, err := db.Servers()
		if err != nil || servers[0].Unreachable != errors.Is(step.err, remote.ErrUnreachable) {
			t.Errorf("after %v: servers = %+v, %v", step.err, servers, err)
		}
	}

	if servers, err := db.Servers(); err != nil || servers[0].HostKey != "ssh-ed25519 AAAA" {
		t.Errorf("servers = %+v, %v", servers, err)
	}
}

func TestScanOfOneServerLeavesTheLastScan(t *testing.T) {
	scannersWithOneFinding(t)
	db := storeWithServer(t)
	j := Job{Scanner: scanner.New(""), Store: db, Servers: &fakeServer{}, MinSeverity: "high"}

	j.Run(t.Context(), Request{Server: "pi"})

	if records, err := db.Findings(time.Now()); err != nil || len(records) != 1 {
		t.Errorf("findings = %+v, %v", records, err)
	}
	if scan, err := db.LastScan(); err != nil || !scan.Finished.IsZero() {
		t.Errorf("last scan = %+v, %v", scan, err)
	}
}

func TestServerThatIsOffIsCheckedFromItsLastList(t *testing.T) {
	scannersWithOneFinding(t)
	db := storeWithServer(t)
	server := &fakeServer{}
	j := Job{Scanner: scanner.New(""), Store: db, Servers: server}
	if err := scanServers(t, j); err != nil {
		t.Fatal(err)
	}
	scanned, err := db.Images()
	if err != nil {
		t.Fatal(err)
	}

	// Another vulnerability gets known while the server is off.
	bin := t.TempDir()
	grype := "#!/bin/sh\n" + `grep -q artifacts "${1#sbom:}" || exit 1
echo '{"matches": [{"vulnerability": {"id": "CVE-1"}, "artifact": {"name": "tar"}},
  {"vulnerability": {"id": "CVE-2"}, "artifact": {"name": "tar"}}]}'`
	if err := os.WriteFile(filepath.Join(bin, "grype"), []byte(grype), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	server.err = remote.ErrUnreachable
	if err := scanServers(t, j); err != nil {
		t.Fatal(err)
	}

	if records, err := db.Findings(time.Now()); err != nil || len(records) != 2 {
		t.Errorf("findings = %+v, %v", records, err)
	}
	if images, err := db.Images(); err != nil || !images[0].LastSeen.Equal(scanned[0].LastSeen) {
		t.Errorf("the date of the scan changed: %+v, %v", images, err)
	}

	// Another machine may be at another address.
	if err := db.MoveServer("pi", "10.0.0.3"); err != nil {
		t.Fatal(err)
	}
	if list, err := db.List("pi"); err != nil || list != nil {
		t.Errorf("the list of the old machine stays: %d bytes, %v", len(list), err)
	}
}
