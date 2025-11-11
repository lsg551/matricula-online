package util

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var intRegex = regexp.MustCompile(`[-]?[0-9]+`)

// SanitizeInt takes a string, removes all non-digit characters, and tries to
// parse it as an integer. If the attempt fails, an error is returned.
//
// Example:
//
//	SanitizeInt("  85 Hits ") // only one number
//	85, nil
//	SanitizeInt("-16 EURO") // only one number with a minus sign
//	-16, nil
//	SanitizeInt("15 April 2023") // multiple numbers, none is taken
//	0, error
//	SanitizeInt("No hits") // no digits at all
//	0, error
//
// The last example errors because after removing non-digit characters,
// the string could not be parsed as a single integer token.
func SanitizeInt(s string) (int, error) {
	matches := intRegex.FindAllString(strings.TrimSpace(s), -1)

	if len(matches) != 1 {
		return 0, fmt.Errorf("could not extract a single integer from string: %q", s)
	}

	n, err := strconv.Atoi(matches[0])
	if err != nil {
		return 0, fmt.Errorf("error parsing integer from string %q: %v", s, err)
	}

	return n, nil
}
