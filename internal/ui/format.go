package ui

import (
	"fmt"

	"github.com/lsg551/matricula-online"
)

// HumanBytes converts a byte count into a human-readable string using binary
// prefixes (e.g., KiB, MiB). It returns the formatted string with two decimal
// places of precision.
func HumanBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// FormatRegisterUrl formats the a church register URL into a human-readable
// string for display purposes.
//
// Example:
//
//	formatRegisterUrl("https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/?pg=1")
//	"/deutschland/dresden/chemnitz/02"
func FormatRegisterUrl(u matricula.URL) string {
	segments, err := u.Parts()
	if err != nil {
		return u.String()
	}
	return fmt.Sprintf("/%s/%s/%s/%s/", segments.Country, segments.Diocese, segments.Parish, segments.Register)
}

// FormatParishUrl formats the a parish URL into a human-readable
// string for display purposes.
//
// Example:
//
//	formatRegisterUrl("https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/")
//	"/deutschland/dresden/chemnitz/"
func FormatParishUrl(u matricula.URL) string {
	segments, err := u.Parts()
	if err != nil {
		return u.String()
	}
	return fmt.Sprintf("/%s/%s/%s/", segments.Country, segments.Diocese, segments.Parish)
}

// Plural returns the plural suffix if count is not 1, and an empty string
// otherwise.
func Plural(count int, plural string) string {
	if count == 1 {
		return ""
	}
	return plural
}
