// Package influx keeps the history of the counts in InfluxDB 2.
package influx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const measurement = "vulnerabilities"

type Config struct {
	URL                string `yaml:"url"`
	Org                string `yaml:"org"`
	Bucket             string `yaml:"bucket"`
	Token              string `yaml:"token"`   // Needs only to write to the bucket.
	CAFile             string `yaml:"ca_file"` // For a certificate from a local CA.
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify"`
}

// Validate starts every error with the name of the wrong option.
func (c Config) Validate() error {
	if u, err := url.Parse(c.URL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("url must be an http or https URL (got: %q)", c.URL)
	}
	if c.Org == "" {
		return errors.New("org is required")
	}
	if c.Bucket == "" {
		return errors.New("bucket is required")
	}
	if c.Token == "" {
		return errors.New("token is required")
	}

	return nil
}

// Counts are the numbers of one app or server.
type Counts struct {
	App          string
	Total        int
	Fixable      int
	Urgent       int
	Exploited    int
	Ignored      int // Not in the numbers above.
	FailedImages int
}

type Client struct {
	config Config
	http   *http.Client
}

func New(config Config) (Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: config.InsecureSkipVerify}
	if config.CAFile != "" {
		authorities, err := readCertificates(config.CAFile)
		if err != nil {
			return Client{}, err
		}
		transport.TLSClientConfig.RootCAs = authorities
	}

	return Client{config: config, http: &http.Client{
		Timeout:   10 * time.Second,
		Transport: transport,
		// A followed redirect can turn the POST into a GET, whose success would look like a write.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func readCertificates(path string) (*x509.CertPool, error) {
	certificate, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(certificate) {
		return nil, fmt.Errorf("no certificate in %s", path)
	}

	return pool, nil
}

// Write saves the counts of all apps as they were at one moment.
func (c Client) Write(ctx context.Context, counts []Counts, at time.Time) error {
	request, err := c.writeRequest(ctx, lines(counts, at))
	if err != nil {
		return err
	}

	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusNoContent {
		reason, _ := io.ReadAll(io.LimitReader(response.Body, 500))
		return fmt.Errorf("influxdb answered %s: %s", response.Status, strings.TrimSpace(string(reason)))
	}

	return nil
}

func (c Client) writeRequest(ctx context.Context, body string) (*http.Request, error) {
	address, err := url.JoinPath(c.config.URL, "api/v2/write")
	if err != nil {
		return nil, err
	}
	query := url.Values{"org": {c.config.Org}, "bucket": {c.config.Bucket}, "precision": {"s"}}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address+"?"+query.Encode(), strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Token "+c.config.Token)
	request.Header.Set("Content-Type", "text/plain; charset=utf-8")

	return request, nil
}

var escapeTag = strings.NewReplacer(",", `\,`, "=", `\=`, " ", `\ `)

// lines is the line protocol of InfluxDB, one line for every app.
func lines(counts []Counts, at time.Time) string {
	var text strings.Builder

	for _, c := range counts {
		fmt.Fprintf(&text, "%s,app=%s total=%di,fixable=%di,urgent=%di,exploited=%di,ignored=%di,failed_images=%di %d\n",
			measurement, escapeTag.Replace(c.App),
			c.Total, c.Fixable, c.Urgent, c.Exploited, c.Ignored, c.FailedImages, at.Unix())
	}

	return text.String()
}
