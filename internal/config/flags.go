package config

// NOTE: these variables are injected at compile time via -ldflags

var (
	Version   = "n/a" // latest git tag
	Revision  = "n/a" // latest git commit hash (short)
	BuildDate = "n/a" // build date in ISO 8601 format
)
