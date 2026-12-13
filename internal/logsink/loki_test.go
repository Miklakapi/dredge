package logsink

import (
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/config"
)

type push struct {
	Streams []struct {
		Stream map[string]string `json:"stream"`
		Values [][2]string       `json:"values"`
	} `json:"streams"`
}

func TestSendsRecordAboveLevel(t *testing.T) {
	var body push
	var user, password string
	requests := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		user, password, _ = r.BasicAuth()
		data, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(data, &body); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	cfg := config.LokiConfig{
		URL:       server.URL,
		Timeout:   time.Second,
		BasicAuth: &config.BasicAuthConfig{Username: "dredge", Password: "secret"},
	}
	log := slog.New(newLoki(t, cfg))

	log.Info("ignored")
	if requests != 0 {
		t.Fatal("a record below the level was sent")
	}

	log.Error("scan failed", "image", "nginx", "error", "no database")
	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}

	if user != "dredge" || password != "secret" {
		t.Errorf("basic auth = %q:%q", user, password)
	}

	stream := body.Streams[0]
	if stream.Stream["job"] != "dredge" || stream.Stream["host"] != "nas" {
		t.Errorf("labels = %v", stream.Stream)
	}

	line := stream.Values[0][1]
	for _, want := range []string{"level=ERROR", `msg="scan failed"`, "image=nginx", `error="no database"`} {
		if !strings.Contains(line, want) {
			t.Errorf("line %q lacks %q", line, want)
		}
	}
	if strings.Contains(line, "time=") {
		t.Errorf("line %q has a time, Loki stores it", line)
	}
}

func TestUnreachableLokiIsReported(t *testing.T) {
	cfg := config.LokiConfig{URL: "http://127.0.0.1:1", Timeout: 100 * time.Millisecond}
	record := slog.NewRecord(time.Now(), slog.LevelError, "nobody listens", 0)

	if err := newLoki(t, cfg).Handle(t.Context(), record); err == nil {
		t.Error("a lost record looks delivered")
	}
}

func TestTrustsOwnCA(t *testing.T) {
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	caFile := filepath.Join(t.TempDir(), "root.crt")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(caFile, certificate, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.LokiConfig{URL: server.URL, Timeout: time.Second, CAFile: caFile}
	slog.New(newLoki(t, cfg)).Error("over TLS")

	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
}

func newLoki(t *testing.T, cfg config.LokiConfig) *Loki {
	t.Helper()
	loki, err := NewLoki(cfg, "warn", "nas")
	if err != nil {
		t.Fatal(err)
	}
	return loki
}
