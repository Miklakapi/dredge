package tags

import "testing"

func TestFindRelease(t *testing.T) {
	releases := []string{"2.31", "2.31.0", "2.31.1", "2.32", "3", "3.1.0rc1", "v9.0.0"}

	for current, want := range map[string]Newer{
		"2.31":     {Patch: "2.31.1", Minor: "2.32", Major: "3"},
		"2.31.1":   {Minor: "2.32", Major: "3"},
		"2":        {Minor: "2.32", Major: "3"},
		"2.32.0":   {Major: "3"},
		"3.0.0":    {},
	} {
		if newer, err := FindRelease(current, releases); err != nil || newer != want {
			t.Errorf("newer than %s = %+v, error = %v, want %+v", current, newer, err, want)
		}
	}
}
