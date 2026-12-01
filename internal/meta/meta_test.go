package meta

import (
	"runtime/debug"
	"strings"
	"testing"
)

// Sinks keep the results of the allocation tests alive, so each test
// measures the value its function returns.
var (
	// versionSink holds the result of GetVersion.
	versionSink string
	// userAgentSink holds the result of UserAgent.
	userAgentSink string
)

// TestModuleVersion verifies that the version comes from Shoutrrr's module in
// the build information, whether Shoutrrr is the program or a dependency.
func TestModuleVersion(t *testing.T) {
	t.Parallel()

	// tests lists build information with the version it should give.
	tests := []struct {
		name string
		info debug.BuildInfo
		want string
	}{
		{
			name: "main module release",
			info: debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "v0.25.0"}},
			want: "v0.25.0",
		},
		{
			name: "main module with uncommitted changes",
			info: debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "v0.25.1-0.20261201000000-abcdef123456+dirty"}},
			want: "v0.25.1-0.20261201000000-abcdef123456+dirty",
		},
		{
			name: "main module from source",
			info: debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: develVersion}},
			want: unknownVersion,
		},
		{
			name: "dependency",
			info: debug.BuildInfo{
				Main: debug.Module{Path: "example.com/app", Version: "v1.2.3"},
				Deps: []*debug.Module{{Path: "example.com/other", Version: "v9.9.9"}, {Path: modulePath, Version: "v0.25.0"}},
			},
			want: "v0.25.0",
		},
		{
			name: "dependency replaced by a fork",
			info: debug.BuildInfo{
				Main: debug.Module{Path: "example.com/app", Version: "v1.2.3"},
				Deps: []*debug.Module{{Path: modulePath, Version: "v0.25.0", Replace: &debug.Module{Path: "example.com/fork", Version: "v0.26.0"}}},
			},
			want: "v0.26.0",
		},
		{
			name: "dependency replaced by a directory",
			info: debug.BuildInfo{
				Main: debug.Module{Path: "example.com/app", Version: "v1.2.3"},
				Deps: []*debug.Module{{Path: modulePath, Version: "v0.25.0", Replace: &debug.Module{Path: "../shoutrrr", Version: develVersion}}},
			},
			want: unknownVersion,
		},
		{
			name: "dependency without a version",
			info: debug.BuildInfo{
				Main: debug.Module{Path: "example.com/app", Version: "v1.2.3"},
				Deps: []*debug.Module{{Path: modulePath}},
			},
			want: unknownVersion,
		},
		{
			name: "not in the build",
			info: debug.BuildInfo{
				Main: debug.Module{Path: "example.com/app", Version: "v1.2.3"},
				Deps: []*debug.Module{{Path: "github.com/containrrr/shoutrrr", Version: "v0.8.0"}},
			},
			want: unknownVersion,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := moduleVersion(&tt.info); got != tt.want {
				t.Errorf("moduleVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestGetVersion verifies that GetVersion reports the version of Shoutrrr's
// module in this binary's build information, and that it reads the build
// information only once rather than on each call.
func TestGetVersion(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	info, ok := debug.ReadBuildInfo()
	if !ok {
		t.Fatal("test binary has no build information")
	}

	if got, want := GetVersion(), moduleVersion(info); got != want {
		t.Errorf("GetVersion() = %q, want %q", got, want)
	}

	if allocs := testing.AllocsPerRun(100, func() { versionSink = GetVersion() }); allocs != 0 {
		t.Errorf("GetVersion() allocated %v times, want 0", allocs)
	}
}

// TestUserAgent verifies that the User-Agent names Shoutrrr and the version
// GetVersion reports without its "v", and that reading it does not allocate.
func TestUserAgent(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	want := "shoutrrr/" + strings.TrimPrefix(GetVersion(), "v")
	if got := UserAgent(); got != want {
		t.Errorf("UserAgent() = %q, want %q", got, want)
	}

	if allocs := testing.AllocsPerRun(100, func() { userAgentSink = UserAgent() }); allocs != 0 {
		t.Errorf("UserAgent() allocated %v times, want 0", allocs)
	}
}
