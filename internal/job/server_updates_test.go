package job

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/Miklakapi/dredge/internal/probe"
	"github.com/Miklakapi/dredge/internal/remote"
	"github.com/Miklakapi/dredge/internal/scanner"
)

var tzdata = probe.Upgrade{Name: "tzdata", From: "1", To: "2"}

// serverUpdatesJob returns the job with the server pi, and what it logs.
func serverUpdatesJob(t *testing.T, server *fakeServer) (Job, *bytes.Buffer) {
	t.Helper()

	logs := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return Job{Scanner: scanner.New(""), Store: storeWithServer(t), Servers: server}, logs
}

func TestServerUpdatesAreSavedAndLoggedOnce(t *testing.T) {
	server := &fakeServer{updates: remote.Updates{Probe: "v1.2.0", Packages: []probe.Upgrade{tzdata, {Name: "libssl3", To: "4", Security: true}}}}
	j, logs := serverUpdatesJob(t, server)

	for range 2 {
		if err := j.runServerUpdates(t.Context(), ""); err != nil {
			t.Fatal(err)
		}
	}

	all, err := j.Store.AllServerUpdates()
	if err != nil || len(all["pi"].Packages) != 2 || all["pi"].Probe != "v1.2.0" || all["pi"].Checked.IsZero() {
		t.Errorf("updates = %+v, %v", all, err)
	}
	if got := strings.Count(logs.String(), "newer package versions"); got != 1 || !strings.Contains(logs.String(), "security=1") {
		t.Errorf("logged %d times: %s", got, logs)
	}

	servers, _ := j.Store.Servers()
	if servers[0].HostKey != "ssh-ed25519 AAAA" {
		t.Errorf("key = %q", servers[0].HostKey)
	}
}

func TestNothingToUpdateIsNotNews(t *testing.T) {
	j, logs := serverUpdatesJob(t, &fakeServer{updates: remote.Updates{Probe: "v1.2.0", Packages: []probe.Upgrade{}}})

	if err := j.runServerUpdates(t.Context(), ""); err != nil {
		t.Fatal(err)
	}

	if all, _ := j.Store.AllServerUpdates(); all["pi"].Problem != "" || all["pi"].Checked.IsZero() {
		t.Errorf("updates = %+v", all["pi"])
	}
	if logs.Len() != 0 {
		t.Errorf("logged: %s", logs)
	}
}

func TestServerThatDoesNotAnswerKeepsWhatItSaid(t *testing.T) {
	server := &fakeServer{updates: remote.Updates{Probe: "v1.2.0", Packages: []probe.Upgrade{tzdata}}}
	j, logs := serverUpdatesJob(t, server)
	if err := j.runServerUpdates(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	first, _ := j.Store.AllServerUpdates()

	server.updates, server.updatesErr = remote.Updates{}, remote.ErrUnreachable
	for range 2 {
		if err := j.runServerUpdates(t.Context(), ""); err != nil {
			t.Fatal(err)
		}
	}
	server.updatesErr = nil
	server.updates = remote.Updates{Probe: "v1.2.0", Packages: []probe.Upgrade{tzdata}}
	logs.Reset()
	if err := j.runServerUpdates(t.Context(), ""); err != nil {
		t.Fatal(err)
	}

	all, _ := j.Store.AllServerUpdates()
	if all["pi"].Problem != "" || all["pi"].Checked.Before(first["pi"].Checked) {
		t.Errorf("after the return = %+v", all["pi"])
	}
	if logs.Len() != 0 {
		t.Errorf("the return was announced: %s", logs)
	}
}

func TestUnreachableServerLeavesAPlainNote(t *testing.T) {
	server := &fakeServer{updatesErr: remote.ErrUnreachable}
	j, logs := serverUpdatesJob(t, server)

	for range 2 {
		if err := j.runServerUpdates(t.Context(), ""); err != nil {
			t.Fatal(err)
		}
	}

	all, _ := j.Store.AllServerUpdates()
	if all["pi"].Problem != "the server did not answer" || !all["pi"].Checked.IsZero() {
		t.Errorf("updates = %+v", all["pi"])
	}
	if got := strings.Count(logs.String(), "server updates not checked"); got != 1 {
		t.Errorf("logged %d times: %s", got, logs)
	}
}

func TestOldProbeIsToldToBeUpdated(t *testing.T) {
	j, _ := serverUpdatesJob(t, &fakeServer{updatesErr: remote.ErrProbeTooOld})

	if err := j.runServerUpdates(t.Context(), ""); err != nil {
		t.Fatal(err)
	}

	if all, _ := j.Store.AllServerUpdates(); !strings.Contains(all["pi"].Problem, "too old") {
		t.Errorf("updates = %+v", all["pi"])
	}
}

func TestServersAnswerOnTheirOwn(t *testing.T) {
	db := storeWithServer(t)
	if err := db.AddServer("gpu", "10.0.0.3"); err != nil {
		t.Fatal(err)
	}
	servers := &meetingServers{}
	servers.asked.Add(2)

	if err := (Job{Store: db, Servers: servers}).runServerUpdates(t.Context(), ""); err != nil {
		t.Fatal(err)
	}

	all, _ := db.AllServerUpdates()
	if len(all) != 2 || all["pi"].Problem != "" || all["gpu"].Problem != "no apt" {
		t.Errorf("updates = %+v", all)
	}
}

func TestRemovedServerIsForgotten(t *testing.T) {
	j, _ := serverUpdatesJob(t, &fakeServer{updates: remote.Updates{Probe: "v1.2.0", Packages: []probe.Upgrade{tzdata}}})
	if err := j.runServerUpdates(t.Context(), ""); err != nil {
		t.Fatal(err)
	}

	if err := j.Store.RemoveServer("pi"); err != nil {
		t.Fatal(err)
	}
	if err := j.runServerUpdates(t.Context(), ""); err != nil {
		t.Fatal(err)
	}

	if all, _ := j.Store.AllServerUpdates(); len(all) != 0 {
		t.Errorf("updates = %+v", all)
	}
}

func TestOneServerIsAskedAndTheOthersKeepTheirResults(t *testing.T) {
	j, _ := serverUpdatesJob(t, &fakeServer{updates: remote.Updates{Probe: "v1.2.0", Packages: []probe.Upgrade{tzdata}}})
	if err := j.Store.AddServer("gpu", "10.0.0.3"); err != nil {
		t.Fatal(err)
	}
	if err := j.runServerUpdates(t.Context(), ""); err != nil {
		t.Fatal(err)
	}

	j.Servers = &fakeServer{updates: remote.Updates{Probe: "v1.2.0", Packages: []probe.Upgrade{}}}
	if err := j.runServerUpdates(t.Context(), "pi"); err != nil {
		t.Fatal(err)
	}

	all, _ := j.Store.AllServerUpdates()
	if len(all) != 2 || len(all["pi"].Packages) != 0 || len(all["gpu"].Packages) != 1 {
		t.Errorf("updates = %+v", all)
	}
}
