// Package logsink sends log records to Grafana Loki.
package logsink

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync"

	"github.com/Miklakapi/dredge/internal/config"
)

// Loki is a slog handler that sends every record in its own request. Dredge logs
// a few lines a day, so there is no queue and no batching.
type Loki struct {
	cfg    config.LokiConfig
	level  slog.Level
	labels map[string]string
	client *http.Client

	text   slog.Handler // Formats the line.
	buffer *bytes.Buffer
	lock   *sync.Mutex
}

func NewLoki(cfg config.LokiConfig, level, host string) (*Loki, error) {
	client, err := newClient(cfg)
	if err != nil {
		return nil, err
	}

	buffer := &bytes.Buffer{}

	return &Loki{
		cfg:    cfg,
		level:  parseLevel(level),
		labels: map[string]string{"job": "dredge", "host": host},
		client: client,
		text: slog.NewTextHandler(buffer, &slog.HandlerOptions{
			Level:       slog.LevelDebug,
			ReplaceAttr: dropTime, // Loki stores the time itself.
		}),
		buffer: buffer,
		lock:   &sync.Mutex{},
	}, nil
}

func newClient(cfg config.LokiConfig) (*http.Client, error) {
	tlsConfig := &tls.Config{InsecureSkipVerify: cfg.InsecureSkipVerify}

	if cfg.CAFile != "" {
		certificate, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, err
		}

		tlsConfig.RootCAs = x509.NewCertPool()
		if !tlsConfig.RootCAs.AppendCertsFromPEM(certificate) {
			return nil, fmt.Errorf("no certificate in %s", cfg.CAFile)
		}
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig

	return &http.Client{Timeout: cfg.Timeout, Transport: transport}, nil
}

func (l *Loki) Enabled(_ context.Context, level slog.Level) bool {
	return level >= l.level
}

func (l *Loki) Handle(ctx context.Context, record slog.Record) error {
	// A failing sink reports on stderr, because logging it would feed it back into itself.
	// slog ignores the error, it is for callers that must know whether a line arrived.
	err := l.push(ctx, record)
	if err != nil {
		fmt.Fprintln(os.Stderr, "loki:", err)
	}

	return err
}

func (l *Loki) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *l
	next.text = l.text.WithAttrs(attrs)
	return &next
}

func (l *Loki) WithGroup(name string) slog.Handler {
	next := *l
	next.text = l.text.WithGroup(name)
	return &next
}

func (l *Loki) push(ctx context.Context, record slog.Record) error {
	line, err := l.format(ctx, record)
	if err != nil {
		return err
	}

	body, err := json.Marshal(map[string]any{
		"streams": []any{map[string]any{
			"stream": l.labels,
			"values": [][2]string{{strconv.FormatInt(record.Time.UnixNano(), 10), line}},
		}},
	})
	if err != nil {
		return err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, l.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if auth := l.cfg.BasicAuth; auth != nil {
		request.SetBasicAuth(auth.Username, auth.Password)
	}

	response, err := l.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode >= 300 {
		return fmt.Errorf("unexpected status: %s", response.Status)
	}

	return nil
}

func (l *Loki) format(ctx context.Context, record slog.Record) (string, error) {
	l.lock.Lock()
	defer l.lock.Unlock()

	l.buffer.Reset()
	if err := l.text.Handle(ctx, record); err != nil {
		return "", err
	}

	return string(bytes.TrimSpace(l.buffer.Bytes())), nil
}

func dropTime(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) == 0 && attr.Key == slog.TimeKey {
		return slog.Attr{}
	}
	return attr
}

func parseLevel(name string) slog.Level {
	switch name {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "error":
		return slog.LevelError
	default:
		return slog.LevelWarn
	}
}
