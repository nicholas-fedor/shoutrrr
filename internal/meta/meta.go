// Package meta reports Shoutrrr's version from Go's build information.
package meta

import (
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
)

// anchor is a type whose package path gives Shoutrrr's module path.
type anchor struct{}

// Versions that the build information records or that this package reports.
const (
	// develVersion is the version the build information gives a module built
	// from a source directory instead of a module version.
	develVersion = "(devel)"
	// unknownVersion is the version reported when the build records none.
	unknownVersion = "unknown"
)

// modulePath is Shoutrrr's module path, which names its module in the
// build information of a binary that imports it. It is this package's import
// path without its directory, so it follows the path in go.mod.
var modulePath = strings.TrimSuffix(reflect.TypeFor[anchor]().PkgPath(), "/internal/meta")

// version is Shoutrrr's version, read once from the build information at
// package initialization.
var version = func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return unknownVersion
	}

	return moduleVersion(info)
}()

// userAgent is the HTTP User-Agent, built once from the version without its
// leading "v".
var userAgent = "shoutrrr/" + strings.TrimPrefix(version, "v")

// UserAgent returns the HTTP User-Agent used by Shoutrrr services.
//
// Returns:
//   - string: "shoutrrr/" followed by the version [GetVersion] reports,
//     without its "v".
func UserAgent() string {
	return userAgent
}

// GetVersion returns the version that the build information of this binary
// records for Shoutrrr's module.
//
// Returns:
//   - string: the version with a "v", such as "v0.25.0", or "unknown" when the
//     build records none.
func GetVersion() string {
	return version
}

// moduleVersion returns the version that build information records for
// Shoutrrr's module.
//
// That module is the main module when Shoutrrr is the program. When another
// program imports Shoutrrr, it is the dependency, or the module a replace
// directive names in its place.
//
// Parameters:
//   - info: the build information of the binary.
//
// Returns:
//   - string: the module's version, or "unknown" when the build records none.
func moduleVersion(info *debug.BuildInfo) string {
	module := &info.Main
	if module.Path != modulePath {
		index := slices.IndexFunc(info.Deps, func(dep *debug.Module) bool { return dep.Path == modulePath })
		if index < 0 {
			return unknownVersion
		}

		module = info.Deps[index]
		if module.Replace != nil {
			module = module.Replace
		}
	}

	if module.Version == "" || module.Version == develVersion {
		return unknownVersion
	}

	return module.Version
}
