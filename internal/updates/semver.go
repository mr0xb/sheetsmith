package updates

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a semantic version (https://semver.org). Build metadata is
// kept for display but ignored when comparing.
type Version struct {
	Major, Minor, Patch int
	Pre                 []string // pre-release identifiers: "1.0.0-rc.1" -> ["rc", "1"]
	Build               string
}

// ParseVersion parses "1.2.3", "v1.2.3", "1.2.3-rc.1", "0.1.0-dev" and
// "1.2.3+42". A missing minor or patch number counts as 0 ("v2" is 2.0.0),
// since tags are sometimes written that way.
func ParseVersion(s string) (Version, error) {
	var v Version
	in := s
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s, v.Build = s[:i], s[i+1:]
	}
	if i := strings.IndexByte(s, '-'); i >= 0 {
		pre := s[i+1:]
		s = s[:i]
		if pre == "" {
			return Version{}, fmt.Errorf("version %q: empty pre-release", in)
		}
		v.Pre = strings.Split(pre, ".")
		for _, id := range v.Pre {
			if id == "" {
				return Version{}, fmt.Errorf("version %q: empty pre-release identifier", in)
			}
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) > 3 || s == "" {
		return Version{}, fmt.Errorf("version %q is not MAJOR.MINOR.PATCH", in)
	}
	nums := [3]int{}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p == "" {
			return Version{}, fmt.Errorf("version %q is not MAJOR.MINOR.PATCH", in)
		}
		nums[i] = n
	}
	v.Major, v.Minor, v.Patch = nums[0], nums[1], nums[2]
	return v, nil
}

// String formats the version without a "v" prefix.
func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if len(v.Pre) > 0 {
		s += "-" + strings.Join(v.Pre, ".")
	}
	if v.Build != "" {
		s += "+" + v.Build
	}
	return s
}

// IsPrerelease reports whether v has pre-release identifiers (e.g. a
// "0.1.0-dev" development build or a "1.0.0-rc.1" release candidate).
func (v Version) IsPrerelease() bool { return len(v.Pre) > 0 }

// Compare returns -1, 0 or +1 when a is older than, the same as, or newer
// than b, following semver precedence: a pre-release is older than its
// release (1.0.0-rc.1 < 1.0.0), numeric identifiers compare as numbers and
// sort before alphanumeric ones, and build metadata is ignored.
func Compare(a, b Version) int {
	for _, d := range [][2]int{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if c := cmpInt(d[0], d[1]); c != 0 {
			return c
		}
	}
	switch {
	case len(a.Pre) == 0 && len(b.Pre) == 0:
		return 0
	case len(a.Pre) == 0:
		return 1
	case len(b.Pre) == 0:
		return -1
	}
	for i := 0; i < len(a.Pre) && i < len(b.Pre); i++ {
		if c := cmpIdent(a.Pre[i], b.Pre[i]); c != 0 {
			return c
		}
	}
	return cmpInt(len(a.Pre), len(b.Pre))
}

func cmpIdent(a, b string) int {
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil:
		return cmpInt(na, nb)
	case errA == nil:
		return -1 // numeric < alphanumeric
	case errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
