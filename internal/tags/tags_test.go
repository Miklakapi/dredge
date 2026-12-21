package tags

import (
	"errors"
	"testing"
)

func TestFind(t *testing.T) {
	tests := []struct {
		name    string
		current string
		tags    []string
		want    Newer
	}{
		{
			name:    "every scope",
			current: "14.2.1",
			tags:    []string{"14.2.0", "14.2.1", "14.2.2", "14.2.10", "14.5.0", "15.0.1", "15.1.0"},
			want:    Newer{Patch: "14.2.10", Minor: "14.5.0", Major: "15.1.0"},
		},
		{
			name:    "numbers are not compared as text",
			current: "2.9.0",
			tags:    []string{"2.10.0", "2.9.1"},
			want:    Newer{Patch: "2.9.1", Minor: "2.10.0", Major: "2.10.0"},
		},
		{
			name:    "two numbers",
			current: "12.4",
			tags:    []string{"12.3", "12.5", "13.0"},
			want:    Newer{Minor: "12.5", Major: "13.0"},
		},
		{
			name:    "up to date",
			current: "3.7.11",
			tags:    []string{"3.7.10", "3.7.11"},
		},
		{
			name:    "prefix",
			current: "v2.38.4",
			tags:    []string{"2.39.0", "v2.38.5", "v2.39.0-rc1"},
			want:    Newer{Patch: "v2.38.5", Minor: "v2.38.5", Major: "v2.38.5"},
		},
		{
			name:    "variant",
			current: "17.12-bookworm",
			tags:    []string{"17.13", "17.13-alpine", "17.13-bookworm", "18.1-bookworm"},
			want:    Newer{Minor: "17.13-bookworm", Major: "18.1-bookworm"},
		},
		{
			name:    "architectures and builds by date are other shapes",
			current: "12.4",
			tags:    []string{"12.5-amd64", "2026122112", "2026122112-arm64"},
		},
		{
			name:    "a hash at the end",
			current: "2024.10.22-7ca5933",
			tags:    []string{"2024.10.22-7ca5933", "2025.1.3-1b2c3d4", "2025.1.3"},
			want:    Newer{Major: "2025.1.3-1b2c3d4"},
		},
		{
			name:    "a version inside the variant",
			current: "18-vectorchord1.5.0",
			tags:    []string{"18-vectorchord1.4.0", "18-vectorchord1.6.0"},
			want:    Newer{Major: "18-vectorchord1.6.0"},
		},
		{
			name:    "another version of the database is never a patch",
			current: "1.0.0-pg18-trixie",
			tags:    []string{"1.0.0-pg19-trixie", "1.0.1-pg18-trixie", "1.0.1-pg19-trixie"},
			want:    Newer{Patch: "1.0.1-pg18-trixie", Minor: "1.0.1-pg18-trixie", Major: "1.0.1-pg19-trixie"},
		},
		{
			name:    "one number",
			current: "8",
			tags:    []string{"7", "9"},
			want:    Newer{Major: "9"},
		},
		{
			name:    "a pre-release is compared with its own kind",
			current: "1.0.0-rc1",
			tags:    []string{"1.0.0", "1.0.0-rc2"},
			want:    Newer{Major: "1.0.0-rc2"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Find(test.current, test.tags)
			if err != nil || got != test.want {
				t.Errorf("Find(%q) = %+v, %v; want %+v", test.current, got, err, test.want)
			}
		})
	}
}

func TestTagWithoutVersion(t *testing.T) {
	for _, tag := range []string{"latest", "stable", "main"} {
		if _, err := Find(tag, []string{"1.0.0"}); !errors.Is(err, ErrUnversioned) {
			t.Errorf("Find(%q) error = %v", tag, err)
		}
	}
}
