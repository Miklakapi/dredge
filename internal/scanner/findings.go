package scanner

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Severities of findings, the lowest first.
var Severities = []string{"unknown", "negligible", "low", "medium", "high", "critical"}

// Finding is one vulnerability of one package.
type Finding struct {
	ID        string // CVE, or the advisory ID when there is no CVE.
	Severity  string // One of Severities.
	Package   string
	Version   string
	FixedIn   string // Empty when there is no fix yet.
	Exploited bool   // Listed in CISA KEV.
	URL       string
}

type grypeMatch struct {
	Vulnerability struct {
		ID             string
		Severity       string
		DataSource     string
		KnownExploited []struct{}
		Fix            struct {
			State    string
			Versions []string
		}
	}
	RelatedVulnerabilities []struct{ ID string }
	Artifact               struct {
		Name, Version string
		Upstreams     []struct{ Name string } // What the package is built from.
	}
}

// The sources of kernel packages of Debian, Ubuntu and Raspberry Pi OS.
var kernelSource = regexp.MustCompile(`^linux(-(signed|meta|hwe|raspi|nvidia|oem|lowlatency|restricted|aws|azure|gcp|\d)[a-z0-9.+-]*)?$`)

// A kernel comes in many packages, which would repeat each of its vulnerabilities.
const kernel = "linux-kernel"

func groupKernel(match grypeMatch) string {
	if upstreams := match.Artifact.Upstreams; len(upstreams) > 0 && kernelSource.MatchString(upstreams[0].Name) {
		return kernel
	}

	return match.Artifact.Name
}

func ownName(match grypeMatch) string {
	return match.Artifact.Name
}

// parseFindings lists each finding under the package that name gives it.
func parseFindings(output []byte, name func(grypeMatch) string) ([]Finding, error) {
	var report struct{ Matches []grypeMatch }
	if err := json.Unmarshal(output, &report); err != nil {
		return nil, fmt.Errorf("grype output: %w", err)
	}

	findings := make([]Finding, 0, len(report.Matches))
	for _, match := range report.Matches {
		finding := toFinding(match)
		finding.Package = name(match)
		findings = append(findings, finding)
	}

	// The same package can be installed in many places.
	slices.SortFunc(findings, compare)
	return slices.CompactFunc(findings, func(a, b Finding) bool { return compare(a, b) == 0 }), nil
}

func toFinding(match grypeMatch) Finding {
	vulnerability := match.Vulnerability

	finding := Finding{
		ID:        cveID(match),
		Severity:  strings.ToLower(vulnerability.Severity),
		Version:   match.Artifact.Version,
		Exploited: len(vulnerability.KnownExploited) > 0,
		URL:       vulnerability.DataSource,
	}
	if vulnerability.Fix.State == "fixed" {
		finding.FixedIn = strings.Join(vulnerability.Fix.Versions, ", ")
	}

	return finding
}

// Grype names findings in libraries after GitHub advisories, which carry the CVE as related.
func cveID(match grypeMatch) string {
	if !strings.HasPrefix(match.Vulnerability.ID, "CVE-") {
		for _, related := range match.RelatedVulnerabilities {
			if strings.HasPrefix(related.ID, "CVE-") {
				return related.ID
			}
		}
	}

	return match.Vulnerability.ID
}

func compare(a, b Finding) int {
	return cmp.Or(cmp.Compare(a.ID, b.ID), cmp.Compare(a.Package, b.Package), cmp.Compare(a.Version, b.Version))
}
