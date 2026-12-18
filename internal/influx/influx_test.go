package influx

import (
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func client(t *testing.T, config Config) Client {
	t.Helper()
	client, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestWrite(t *testing.T) {
	var request, token, body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, _ := io.ReadAll(r.Body)
		request, token, body = r.Method+" "+r.URL.String(), r.Header.Get("Authorization"), string(content)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	influxdb := client(t, Config{URL: server.URL, Org: "home", Bucket: "dredge", Token: "secret"})
	counts := []Counts{
		{App: "immich", Total: 6, Fixable: 5, Urgent: 4, Exploited: 3, Ignored: 2, FailedImages: 1},
		{App: "server: my box"},
	}
	if err := influxdb.Write(t.Context(), counts, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}

	if request != "POST /api/v2/write?bucket=dredge&org=home&precision=s" || token != "Token secret" {
		t.Errorf("request = %q, token = %q", request, token)
	}
	want := "vulnerabilities,app=immich total=6i,fixable=5i,urgent=4i,exploited=3i,ignored=2i,failed_images=1i 100\n" +
		`vulnerabilities,app=server:\ my\ box total=0i,fixable=0i,urgent=0i,exploited=0i,ignored=0i,failed_images=0i 100` + "\n"
	if body != want {
		t.Errorf("body = %q", body)
	}
}

func TestWriteTellsWhyItWasRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unauthorized access", http.StatusUnauthorized)
	}))
	defer server.Close()

	err := client(t, Config{URL: server.URL}).Write(t.Context(), nil, time.Now())
	if err == nil || !strings.Contains(err.Error(), "unauthorized access") {
		t.Errorf("error = %v", err)
	}
}

func TestWriteChecksTheCertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	path := filepath.Join(t.TempDir(), "ca.pem")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(path, certificate, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := client(t, Config{URL: server.URL, CAFile: path}).Write(t.Context(), nil, time.Now()); err != nil {
		t.Error(err)
	}
	if err := client(t, Config{URL: server.URL}).Write(t.Context(), nil, time.Now()); err == nil {
		t.Error("an unknown certificate was accepted")
	}
	if err := client(t, Config{URL: server.URL, InsecureSkipVerify: true}).Write(t.Context(), nil, time.Now()); err != nil {
		t.Error(err)
	}
}
