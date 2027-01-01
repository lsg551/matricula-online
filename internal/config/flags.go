// Package config contains global configuration and and build flags.
package config

import "runtime/debug"

// NOTE: these variables are injected at compile time via -ldflags.
// A build without them (a local "go build" or "go install") takes what Go
// stores in every binary instead; see fillFromBuildInfo.

// unset is the value of a variable that a build did not set.
const unset = "n/a"

var (
	Version   = unset // latest git tag
	Revision  = unset // latest git commit hash (short)
	BuildDate = unset // build date in RFC3339 format
)

func init() {
	if bi, ok := debug.ReadBuildInfo(); ok {
		fillFromBuildInfo(bi)
	}
}

const (
	// develVersion is what Go records as the version of a build without
	// version-control data.
	develVersion = "(devel)"
	// revisionLen is the number of characters of a commit hash that are shown.
	revisionLen = 7
)

// fillFromBuildInfo fills the variables that a build left at their default
// with the build information of the binary. "go install" records the version
// of the module; a build in a git repository records a version derived from
// the latest tag, the commit and the time of the commit. A release build sets
// all three variables and takes nothing from here.
func fillFromBuildInfo(bi *debug.BuildInfo) {
	if bi == nil {
		return
	}

	if Version == unset && bi.Main.Version != "" && bi.Main.Version != develVersion {
		Version = bi.Main.Version
	}

	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			if Revision == unset && s.Value != "" {
				Revision = s.Value[:min(len(s.Value), revisionLen)]
			}
		case "vcs.time":
			if BuildDate == unset && s.Value != "" {
				BuildDate = s.Value
			}
		}
	}
}
