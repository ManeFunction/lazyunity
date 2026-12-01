package unity

import (
	"regexp"
	"strings"
)

// PackageRef is a UPM package name, optionally with a pinned version, as
// written com.example.package@1.2.0.
type PackageRef struct {
	Name    string
	Version string // "" for none
}

var packageRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(@[A-Za-z0-9][A-Za-z0-9.+_-]*)?$`)

// ValidPackageRef reports whether s is a package name, optionally with
// @version.
func ValidPackageRef(s string) bool { return packageRef.MatchString(strings.TrimSpace(s)) }

// ParsePackageRef splits s into its name and pinned version. A version
// written as v2.3.4 is 2.3.4, as UPM wants it.
func ParsePackageRef(s string) PackageRef {
	name, version, _ := strings.Cut(strings.TrimSpace(s), "@")
	if len(version) > 1 && (version[0] == 'v' || version[0] == 'V') && version[1] >= '0' && version[1] <= '9' {
		version = version[1:]
	}
	return PackageRef{Name: name, Version: version}
}

// String writes the ref back: the name, with @version when pinned.
func (r PackageRef) String() string {
	if r.Version == "" {
		return r.Name
	}
	return r.Name + "@" + r.Version
}

// PackageNames are the names of refs.
func PackageNames(refs []string) []string {
	out := make([]string, len(refs))
	for i, ref := range refs {
		out[i] = ParsePackageRef(ref).Name
	}
	return out
}
