package docker

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// serve answers on a unix socket, like the Docker daemon does.
func serve(t *testing.T, status int, body string) Client {
	t.Helper()

	// t.TempDir is too long for a socket path on macOS.
	dir, err := os.MkdirTemp("", "dredge")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	socket := filepath.Join(dir, "docker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	return New(socket)
}

func TestRunningContainers(t *testing.T) {
	client := serve(t, http.StatusOK, `[
		{"Names": ["/portainer"], "Image": "portainer/portainer-ce:2.33", "ImageID": "sha256:b"},
		{"Names": ["/ix-loki-loki-1"], "Image": "grafana/loki:3.5", "ImageID": "sha256:a",
		 "Labels": {"com.docker.compose.project": "ix-loki"}}
	]`)

	containers, err := client.RunningContainers()
	if err != nil {
		t.Fatal(err)
	}

	want := []Container{
		{App: "loki", Name: "ix-loki-loki-1", Image: "grafana/loki:3.5", ImageID: "sha256:a"},
		{App: "portainer", Name: "portainer", Image: "portainer/portainer-ce:2.33", ImageID: "sha256:b"},
	}
	if !slices.Equal(containers, want) {
		t.Errorf("containers = %+v", containers)
	}
}

func TestImagesAreListedOnce(t *testing.T) {
	images := Images([]Container{
		{App: "affine", Image: "redis:8", ImageID: "sha256:a"},
		{App: "immich", Image: "redis:8", ImageID: "sha256:a"},
		{App: "immich", Image: "redis:8", ImageID: "sha256:a"},
	})

	if len(images) != 1 || !slices.Equal(images[0].Apps, []string{"affine", "immich"}) {
		t.Errorf("images = %+v", images)
	}
}

func TestDaemonError(t *testing.T) {
	if _, err := serve(t, http.StatusForbidden, "denied").RunningContainers(); err == nil {
		t.Error("a refused request is not an empty list")
	}
}

func TestImageDetails(t *testing.T) {
	client := serve(t, http.StatusOK, `{
		"RepoDigests": ["grafana/loki@sha256:a"],
		"Config": {"Labels": {
			"org.opencontainers.image.source": "https://github.com/grafana/loki",
			"org.opencontainers.image.version": "3.7.11"
		}}
	}`)

	details, err := client.Details("sha256:a")
	if err != nil {
		t.Fatal(err)
	}

	want := Details{Digest: "sha256:a", Source: "https://github.com/grafana/loki", Version: "3.7.11"}
	if details != want {
		t.Errorf("details = %+v", details)
	}
}

func TestImageBuiltOnTheHost(t *testing.T) {
	client := serve(t, http.StatusOK, `{"RepoDigests": null, "Config": {"Labels": null}}`)

	if details, err := client.Details("sha256:a"); err != nil || details != (Details{}) {
		t.Errorf("details = %+v, %v", details, err)
	}
}
