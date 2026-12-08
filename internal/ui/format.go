package ui

import (
	"fmt"

	"github.com/lsg551/matricula-online"
)

// HumanBytes converts a byte count into a human-readable string using binary
// prefixes (e.g., KiB, MiB). It returns the formatted string with two decimal
// places of precision.
func HumanBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// FormatRegisterURL formats the a church register URL into a human-readable
// string for display purposes.
//
// Example:
//
//	formatRegisterUrl("https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/?pg=1")
//	"/deutschland/dresden/chemnitz/02"
func FormatRegisterURL(u matricula.URL) string {
	segments, err := u.Parts()
	if err != nil {
		return u.String()
	}
	return fmt.Sprintf("/%s/%s/%s/%s/", segments.Country, segments.Diocese, segments.Parish, segments.Register)
}

// FormatParishURL formats the a parish URL into a human-readable
// string for display purposes.
//
// Example:
//
//	formatRegisterUrl("https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/")
//	"/deutschland/dresden/chemnitz/"
func FormatParishURL(u matricula.URL) string {
	segments, err := u.Parts()
	if err != nil {
		return u.String()
	}
	return fmt.Sprintf("/%s/%s/%s/", segments.Country, segments.Diocese, segments.Parish)
}

// integer is the set of integer types accepted by [Plural].
type integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}

// Plural returns the plural suffix if count is not 1, and an empty string
// otherwise.
func Plural[N integer](count N, plural string) string {
	if count == 1 {
		return ""
	}
	return plural
}
