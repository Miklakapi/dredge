package mcptools

import (
	"fmt"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/store"
)

type updatesInput struct{}

// updates tells which running images have a newer version, as the page of updates does.
func (t tools) updates(updatesInput) (string, error) {
	versions, err := t.store.AllVersions()
	if err != nil {
		return "", err
	}
	if len(versions) == 0 {
		return "No look for newer versions finished yet, so nothing is known.", nil
	}

	images, err := t.store.Images()
	if err != nil {
		return "", err
	}
	scan, err := t.store.LastScan()
	if err != nil {
		return "", err
	}
	stopped := store.Gone(images, scan.AppsChecked)

	var newer, floating, unchecked []string
	current := 0
	var checked time.Time

	for _, image := range images {
		v, known := versions[image.Name]
		if !known || stopped[image.App] {
			continue
		}
		checked = latest(checked, v.Checked)

		name := image.App + " " + oneLine(image.Name)
		switch {
		case v.Floating:
			floating = append(floating, name+running(v.Version))
		case v.HasUpdate():
			newer = append(newer, name+": "+newerVersions(v))
		case v.Problem != "":
			unchecked = append(unchecked, name+" ("+oneLine(v.Problem)+")")
		default:
			current++
		}
	}

	var text strings.Builder
	fmt.Fprintf(&text, "Newer versions looked for %s; %d images are up to date.\n", checked.Format("2006-01-02 15:04"), current)
	if len(newer) > 0 {
		text.WriteString("app image: newer versions (patch keeps the major and minor version, minor the major one)\n")
		text.WriteString(strings.Join(newer, "\n") + "\n")
	}
	if len(floating) > 0 {
		fmt.Fprintf(&text, "Tag holds no version, so updates cannot be seen. Pin one: %s\n", strings.Join(floating, ", "))
	}
	if len(unchecked) > 0 {
		fmt.Fprintf(&text, "NOT checked: %s\n", strings.Join(unchecked, ", "))
	}

	return text.String(), nil
}

func running(version string) string {
	if version == "" {
		return ""
	}

	return " (runs " + oneLine(version) + ")"
}

// newerVersions names each version once, in the narrowest scope that has it.
func newerVersions(v store.Versions) string {
	var found []string
	if v.Patch != "" {
		found = append(found, "patch "+oneLine(v.Patch))
	}
	if v.Minor != "" && v.Minor != v.Patch {
		found = append(found, "minor "+oneLine(v.Minor))
	}
	if v.Major != "" && v.Major != v.Minor {
		found = append(found, "major "+oneLine(v.Major))
	}

	text := strings.Join(found, ", ")
	if strings.HasPrefix(v.Source, "https://") || strings.HasPrefix(v.Source, "http://") {
		text += "; project " + oneLine(v.Source)
	}

	return text
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}

	return a
}
