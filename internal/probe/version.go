package probe

import (
	"slices"
	"strconv"
	"strings"
)

// MinVersion is the oldest probe that dredge works with for the newer versions of packages.
// Raise it in the release that asks the probe for something new.
const MinVersion = "1.2.0"

// Supported tells whether a probe of this version is new enough. A version that is not a number,
// like the one of a build from source, is taken for new.
func Supported(version string) bool {
	have, known := numbers(version)
	if !known {
		return true
	}
	need, _ := numbers(MinVersion)

	return slices.Compare(have, need) >= 0
}

// numbers reads "v1.2.3", "1.2.3" or "1.2.3-rc1".
func numbers(version string) ([]int, bool) {
	core, _, _ := strings.Cut(strings.TrimPrefix(version, "v"), "-")

	var parsed []int
	for _, part := range strings.Split(core, ".") {
		number, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		parsed = append(parsed, number)
	}

	return parsed, true
}
