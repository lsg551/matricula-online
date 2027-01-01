package config

import (
	"runtime/debug"
	"testing"
)

// values is the state of the three package variables.
type values struct {
	Version   string
	Revision  string
	BuildDate string
}

// use sets the package variables for one test and restores them when it ends.
func use(t *testing.T, v values) {
	t.Helper()

	before := values{Version, Revision, BuildDate}
	t.Cleanup(func() {
		Version, Revision, BuildDate = before.Version, before.Revision, before.BuildDate
	})
	Version, Revision, BuildDate = v.Version, v.Revision, v.BuildDate
}

func current() values {
	return values{Version, Revision, BuildDate}
}

// Test_fillFromBuildInfo checks that the build information fills only the
// variables that a build left at their default.
//
//nolint:paralleltest // changes package variables
func Test_fillFromBuildInfo(t *testing.T) {
	const (
		// commit has the length of a git commit hash.
		commit     = "0123456789abcdef0123456789abcdef01234567"
		short      = "0123456"
		commitTime = "2027-01-01T18:49:50Z"
		pseudo     = "v0.1.0-rc.3.0.20270101184950-0123456789ab+dirty"
		built      = "2027-01-01T11:34:56Z"
		module     = "github.com/lsg551/matricula-online"
	)

	// installed is what "go install" at a version records: the version of the
	// module, and nothing about a commit.
	installed := &debug.BuildInfo{
		Main:     debug.Module{Path: module, Version: "v0.1.0"},
		Settings: []debug.BuildSetting{{Key: "-compiler", Value: "gc"}},
	}
	// local is what "go build" records in the git repository: a version
	// derived from the latest tag and the commit, and the commit itself.
	local := &debug.BuildInfo{
		Main: debug.Module{Path: module, Version: pseudo},
		Settings: []debug.BuildSetting{
			{Key: "-compiler", Value: "gc"},
			{Key: "vcs.time", Value: commitTime},
			{Key: "vcs.revision", Value: commit},
			{Key: "vcs.modified", Value: "true"},
		},
	}
	// noRepository is what a build without version-control data records.
	noRepository := &debug.BuildInfo{
		Main:     debug.Module{Path: module, Version: develVersion},
		Settings: []debug.BuildSetting{{Key: "-compiler", Value: "gc"}},
	}
	// everything is a build that recorded a version and git data besides the
	// release flags.
	everything := &debug.BuildInfo{
		Main: debug.Module{Path: module, Version: "v0.1.0"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: commit},
			{Key: "vcs.time", Value: commitTime},
		},
	}

	tests := []struct {
		name   string
		before values
		bi     *debug.BuildInfo
		want   values
	}{
		{
			name:   "go install",
			before: values{unset, unset, unset},
			bi:     installed,
			want:   values{"v0.1.0", unset, unset},
		},
		{
			name:   "local build",
			before: values{unset, unset, unset},
			bi:     local,
			want:   values{pseudo, short, commitTime},
		},
		{
			name:   "build without version-control data",
			before: values{unset, unset, unset},
			bi:     noRepository,
			want:   values{unset, unset, unset},
		},
		{
			name:   "release flags set",
			before: values{"v1.0.0", "abcdef1", built},
			bi:     everything,
			want:   values{"v1.0.0", "abcdef1", built},
		},
		{
			name:   "no build information",
			before: values{unset, unset, unset},
			bi:     nil,
			want:   values{unset, unset, unset},
		},
		{
			name:   "only the version set by flags",
			before: values{"v1.2.3", unset, unset},
			bi:     local,
			want:   values{"v1.2.3", short, commitTime},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			use(t, tt.before)

			fillFromBuildInfo(tt.bi)

			if got := current(); got != tt.want {
				t.Errorf("after fillFromBuildInfo():\n got  %+v\n want %+v", got, tt.want)
			}
		})
	}
}
