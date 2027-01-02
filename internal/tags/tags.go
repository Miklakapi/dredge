// Package tags finds the newer versions of an image among the tags of its repository,
// and of a package among its releases.
package tags

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strconv"
)

// Newer are the newest tags above the current one, each within its own scope.
// A scope is empty when it holds nothing newer. The wider scopes contain the narrower ones.
type Newer struct {
	Patch string // The same major and minor version, e.g. 14.2.1 -> 14.2.2.
	Minor string // The same major version, e.g. 14.2.1 -> 14.5.0.
	Major string // Any version, e.g. 14.2.1 -> 15.0.0.
}

// ErrUnversioned is for tags like latest or stable, which say nothing to compare.
var ErrUnversioned = errors.New("the tag holds no version")

var (
	digits        = regexp.MustCompile(`\d+`)
	dottedNumbers = regexp.MustCompile(`\d+(?:\.\d+)*`)
	hash          = regexp.MustCompile(`-[0-9a-f]{7,40}$`)
)

// Versioned tells whether the tag holds a version at all, unlike latest or stable.
func Versioned(tag string) bool {
	_, ok := parse(tag)
	return ok
}

// Find looks only at tags of the same shape as the current one, so a tag with a different
// variant (-alpine), prefix (v) or a pre-release (-rc1) is never offered.
func Find(current string, tags []string) (Newer, error) {
	return find(parse, current, tags)
}

// FindRelease is Find for the releases of a package, where 2.31 and 2.31.1 are of one shape.
func FindRelease(current string, releases []string) (Newer, error) {
	return find(parseRelease, current, releases)
}

func find(parse func(string) (version, bool), current string, tags []string) (Newer, error) {
	now, ok := parse(current)
	if !ok {
		return Newer{}, ErrUnversioned
	}

	patch, minor, major := scope{depth: 2}, scope{depth: 1}, scope{depth: 0}

	for _, tag := range tags {
		candidate, ok := parse(tag)
		if !ok || candidate.shape != now.shape || candidate.compare(now) <= 0 {
			continue
		}

		for _, s := range []*scope{&patch, &minor, &major} {
			s.offer(tag, candidate, now)
		}
	}

	return Newer{Patch: patch.tag, Minor: minor.tag, Major: major.tag}, nil
}

// scope keeps the newest tag that shares the first depth numbers of the version with the current one.
// Only the major scope accepts a change of the variant, e.g. of the Postgres version in 1.0-pg18.
type scope struct {
	depth int
	tag   string
	best  version
}

func (s *scope) offer(tag string, candidate, current version) {
	depth := min(s.depth, len(current.core))
	shared := slices.Equal(candidate.core[:depth], current.core[:depth])
	sameVariant := s.depth == 0 || slices.Equal(candidate.variant, current.variant)

	if shared && sameVariant && (s.tag == "" || candidate.compare(s.best) > 0) {
		s.tag, s.best = tag, candidate
	}
}

type version struct {
	shape   string // The tag with every number replaced, which tells the variant.
	core    []int  // The first number with dots, which is the version of the software.
	variant []int  // The other numbers of the tag, e.g. 18 in 1.0.0-pg18-trixie.
}

func (v version) compare(other version) int {
	return cmp.Or(slices.Compare(v.core, other.core), slices.Compare(v.variant, other.variant))
}

func parse(tag string) (version, bool) {
	tag = withoutHash(tag)

	runs := dottedNumbers.FindAllString(tag, -1)
	if len(runs) == 0 {
		return version{}, false
	}

	core, ok := split(runs[0])
	if !ok {
		return version{}, false
	}
	var variant []int
	for _, run := range runs[1:] {
		numbers, ok := split(run)
		if !ok {
			return version{}, false
		}
		variant = append(variant, numbers...)
	}

	return version{shape: digits.ReplaceAllString(tag, "#"), core: core, variant: variant}, true
}

// Missing numbers of a release are zeros, so 2.31 is the same as 2.31.0.
func parseRelease(release string) (version, bool) {
	v, ok := parse(release)
	v.shape = dottedNumbers.ReplaceAllString(withoutHash(release), "#")
	v.core = append(v.core, make([]int, max(0, 6-len(v.core)))...)

	return v, ok
}

func split(run string) ([]int, bool) {
	var numbers []int
	for _, part := range digits.FindAllString(run, -1) {
		number, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		numbers = append(numbers, number)
	}

	return numbers, true
}

// A commit hash ends many tags and is different in each, so it is no part of the shape.
func withoutHash(tag string) string {
	return hash.ReplaceAllStringFunc(tag, func(found string) string {
		if digits.MatchString(found) {
			return "-HASH"
		}

		return found
	})
}
