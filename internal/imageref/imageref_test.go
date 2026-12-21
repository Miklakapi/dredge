package imageref

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		reference string
		want      Ref
	}{
		{"caddy:2.11.9", Ref{"docker.io", "library/caddy", "2.11.9", ""}},
		{"grafana/loki:3.7.11", Ref{"docker.io", "grafana/loki", "3.7.11", ""}},
		{"ghcr.io/jellyfin/jellyfin:12.4", Ref{"ghcr.io", "jellyfin/jellyfin", "12.4", ""}},
		{"ghcr.io/immich-app/postgres:18-vectorchord1.5.0", Ref{"ghcr.io", "immich-app/postgres", "18-vectorchord1.5.0", ""}},
		{"ghcr.io/corentinth/it-tools:2024.10.22-7ca5933", Ref{"ghcr.io", "corentinth/it-tools", "2024.10.22-7ca5933", ""}},
		{"redis", Ref{"docker.io", "library/redis", "latest", ""}},
		{"localhost:5000/app:1", Ref{"localhost:5000", "app", "1", ""}},
		{"redis@sha256:abc", Ref{"docker.io", "library/redis", "", "sha256:abc"}},
		{"redis:8@sha256:abc", Ref{"docker.io", "library/redis", "8", "sha256:abc"}},
	}

	for _, test := range tests {
		got, err := Parse(test.reference)
		if err != nil || got != test.want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", test.reference, got, err, test.want)
		}
	}
}

func TestImageWithoutAName(t *testing.T) {
	for _, reference := range []string{"", "sha256:0123abcd", ":1"} {
		if _, err := Parse(reference); err == nil {
			t.Errorf("Parse(%q) accepted", reference)
		}
	}
}
