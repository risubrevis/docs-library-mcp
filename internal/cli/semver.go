package cli

import (
	"cmp"
	"strconv"
	"strings"
)

// compareVersions orders two version strings, accepting an optional leading
// "v" on either side, returning -1, 0, or 1. Strings that do not parse as
// semver — the unstamped "dev" above all — sort below every release, so
// development builds are always offered the newest one.
func compareVersions(a, b string) int {
	parsedA, parsedB := parseVersion(a), parseVersion(b)
	switch {
	case !parsedA.valid && !parsedB.valid:
		return strings.Compare(a, b)
	case !parsedA.valid:
		return -1
	case !parsedB.valid:
		return 1
	}
	if result := cmp.Compare(parsedA.major, parsedB.major); result != 0 {
		return result
	}
	if result := cmp.Compare(parsedA.minor, parsedB.minor); result != 0 {
		return result
	}
	if result := cmp.Compare(parsedA.patch, parsedB.patch); result != 0 {
		return result
	}
	return comparePrerelease(parsedA.prerelease, parsedB.prerelease)
}

type semverParts struct {
	major, minor, patch int
	prerelease          string
	valid               bool
}

// parseVersion accepts the X.Y.Z shape GitHub release tags use, tolerating a
// "v" prefix, a prerelease suffix, and build metadata.
func parseVersion(raw string) semverParts {
	version := strings.TrimPrefix(raw, "v")
	if at := strings.IndexByte(version, '+'); at >= 0 {
		version = version[:at]
	}
	core, prerelease := version, ""
	if at := strings.IndexByte(version, '-'); at >= 0 {
		core, prerelease = version[:at], version[at+1:]
	}
	components := strings.Split(core, ".")
	if len(components) > 3 {
		return semverParts{}
	}
	numbers := [3]int{}
	for i, component := range components {
		number, err := strconv.Atoi(component)
		if err != nil {
			return semverParts{}
		}
		numbers[i] = number
	}
	return semverParts{major: numbers[0], minor: numbers[1], patch: numbers[2], prerelease: prerelease, valid: true}
}

// comparePrerelease implements the semver rule that a release outranks its
// prereleases, with dot-separated identifiers compared left to right.
func comparePrerelease(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}
	aIDs, bIDs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(aIDs) && i < len(bIDs); i++ {
		if result := comparePrereleaseIdentifier(aIDs[i], bIDs[i]); result != 0 {
			return result
		}
	}
	return cmp.Compare(len(aIDs), len(bIDs))
}

// comparePrereleaseIdentifier follows semver: numeric identifiers compare
// numerically and rank below alphanumeric ones, the rest compare lexically.
func comparePrereleaseIdentifier(a, b string) int {
	aNumeric, aErr := strconv.Atoi(a)
	bNumeric, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		return cmp.Compare(aNumeric, bNumeric)
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}
