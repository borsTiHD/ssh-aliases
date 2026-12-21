package update

import (
	"regexp"
	"strings"
)

var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

type parsedVersion struct {
	numbers    [3]string
	prerelease bool
	metadata   bool
}

func parseVersion(value string) (parsedVersion, bool) {
	match := versionPattern.FindStringSubmatch(value)
	if match == nil {
		return parsedVersion{}, false
	}
	for _, suffix := range match[4:] {
		if suffix == "" {
			continue
		}
		for _, part := range strings.Split(suffix[1:], ".") {
			if part == "" {
				return parsedVersion{}, false
			}
			if suffix[0] == '-' && len(part) > 1 && part[0] == '0' &&
				strings.Trim(part, "0123456789") == "" {
				return parsedVersion{}, false
			}
		}
	}
	return parsedVersion{
		numbers:    [3]string{match[1], match[2], match[3]},
		prerelease: match[4] != "", metadata: match[5] != "",
	}, true
}

func compareNumbers(left, right parsedVersion) int {
	for i, a := range left.numbers {
		b := right.numbers[i]
		if len(a) != len(b) {
			if len(a) > len(b) {
				return 1
			}
			return -1
		}
		if result := strings.Compare(a, b); result != 0 {
			return result
		}
	}
	return 0
}

func stableVersion(value string) (parsedVersion, bool) {
	version, ok := parseVersion(value)
	return version, ok && !version.prerelease && !version.metadata
}
