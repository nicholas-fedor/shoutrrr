// Package meta provides functionality to parse and manage metadata information
// for Shoutrrr using Go's debug.ReadBuildInfo and GoReleaser build flags.
package meta

import (
	"fmt"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"time"
)

// Info holds version information for Shoutrrr.
type Info struct {
	Version string
	Commit  string
	Date    string
}

// Constants for repeated string values.
const (
	// develVersion is the version the build information gives a module built
	// from a source directory instead of a module version.
	develVersion    = "(devel)"
	devVersion      = "dev"
	unknownValue    = "unknown"
	commitSHALength = 7 // Length to shorten Git commit SHA
)

// These values are populated by GoReleaser during release builds.
var (
	// Version is the Shoutrrr version (e.g., "v0.0.1").
	Version = devVersion
	// Commit is the Git commit SHA (e.g., "abc123").
	Commit = unknownValue
	// Date is the build or commit timestamp in RFC3339 format (e.g., "2025-05-07T00:00:00Z").
	Date = unknownValue
)

// modulePath is Shoutrrr's module path, which names its module in the
// build information of a binary that imports it. It is this package's import
// path without its directory, so it follows the path in go.mod.
var modulePath = strings.TrimSuffix(reflect.TypeFor[Info]().PkgPath(), "/internal/meta")

// userAgent is the HTTP User-Agent, built once from [GetVersion] at package
// initialization and given without the version's leading "v".
var userAgent = "shoutrrr/" + strings.TrimPrefix(GetVersion(), "v")

// UserAgent returns the HTTP User-Agent used by Shoutrrr services.
//
// The value is built once, when the package is initialized, so a later
// change to [Version] does not change it.
//
// Returns:
//   - string: "shoutrrr/" followed by the version [GetVersion] reports,
//     without its "v".
func UserAgent() string {
	return userAgent
}

// GetMetaStr returns the formatted version string, including commit info only if available.
func GetMetaStr() string {
	version := GetVersion()
	date := GetDate()
	commit := GetCommit()

	if commit == unknownValue {
		return fmt.Sprintf("%s (Built on %s)", version, date)
	}

	return fmt.Sprintf("%s (Built on %s from Git SHA %s)", version, date, commit)
}

// GetVersion returns the Shoutrrr version of this binary.
//
// A release build reports the version GoReleaser set. Any other build reports
// the version its build information records for Shoutrrr's module.
//
// Returns:
//   - string: the version with a "v", such as "v0.25.0", or "unknown" when the
//     build records none.
func GetVersion() string {
	switch Version {
	case devVersion, "":
		info, ok := debug.ReadBuildInfo()
		if !ok {
			return unknownValue
		}

		return moduleVersion(info)
	case "v":
		return unknownValue
	default:
		// GoReleaser sets the version without its "v", so add one if it is missing.
		return "v" + strings.TrimPrefix(Version, "v")
	}
}

// GetCommit returns the commit SHA, using debug.ReadBuildInfo for source builds
// or GoReleaser variables for release builds.
func GetCommit() string {
	// Return Commit if set by GoReleaser (non-empty and not "unknown")
	if Commit != unknownValue && Commit != "" {
		if len(Commit) >= commitSHALength {
			return Commit[:commitSHALength]
		}

		return Commit
	}

	// Try to get commit from debug.ReadBuildInfo for source builds
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" && setting.Value != "" {
				if len(setting.Value) >= commitSHALength {
					return setting.Value[:commitSHALength]
				}

				return setting.Value
			}
		}
	}

	// Fallback to unknown if no commit is found
	return unknownValue
}

// GetDate returns the build or commit date, using debug.ReadBuildInfo for source builds
// or GoReleaser variables for release builds.
func GetDate() string {
	date := Date

	// If building from source (not GoReleaser), try to get date from debug.ReadBuildInfo
	if date == unknownValue || date == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, setting := range info.Settings {
				if setting.Key == "vcs.time" {
					if t, err := time.Parse(time.RFC3339, setting.Value); err == nil {
						return t.Format("2006-01-02") // Shorten to YYYY-MM-DD
					}
				}
			}
		}
		// Fallback to current date if no VCS time is available
		return time.Now().UTC().Format("2006-01-02")
	}

	// Shorten date if provided by GoReleaser
	if date != "" && date != unknownValue {
		if t, err := time.Parse(time.RFC3339, date); err == nil {
			return t.Format("2006-01-02") // Shorten to YYYY-MM-DD
		}
	}

	// Fallback to current date if date is invalid
	return time.Now().UTC().Format("2006-01-02")
}

// GetMetaInfo returns version information by combining GetVersion, GetCommit, and GetDate.
func GetMetaInfo() Info {
	return Info{
		Version: GetVersion(),
		Commit:  GetCommit(),
		Date:    GetDate(),
	}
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
			return unknownValue
		}

		module = info.Deps[index]
		if module.Replace != nil {
			module = module.Replace
		}
	}

	if module.Version == "" || module.Version == develVersion {
		return unknownValue
	}

	return module.Version
}
