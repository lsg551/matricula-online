package validators

import (
	"fmt"
	"net/url"
)

// ValidateYear checks if the provided string is a valid year (4-digit,
// non-negative) and returns an error if not.
func ValidateYear(i int) error {
	if i < 0 {
		return fmt.Errorf("end-year must be non-negative: %v", i)
	}
	if i <= 999 || i >= 3000 {
		return fmt.Errorf("end-year must be a valid 4-digit year (e.g., 1850): %v", i)
	}
	return nil
}

// ValidateURL checks if the provided string is a valid URL and returns an
// error if not.
func ValidateURL(s string) error {
	if s == "" {
		return fmt.Errorf("URL must not be empty")
	}
	if _, err := url.ParseRequestURI(s); err != nil {
		return fmt.Errorf("invalid URL %q: %w", s, err)
	}
	return nil
}

func ValidateSTDIN(s string) error {
	if s != "-" {
		return fmt.Errorf("value must be '-' to read from STDIN: %v", s)
	}
	return nil
}

func ValidateFilepath(s string) error {
	if s == "" || s == "-" {
		return fmt.Errorf("filepath must not be empty or '-'")
	}
	return nil
}
