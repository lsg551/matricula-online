package util

import "testing"

// makeLongDigits returns a string of n '9' digits.
func makeLongDigits(n int) string {
	if n <= 0 {
		return ""
	}
	b := make([]byte, n)
	for i := range b {
		b[i] = '9'
	}
	return string(b)
}

var posTests = []struct {
	input    string
	expected int
}{
	{"2006", 2006},
	{"  85 Hits ", 85},
	{" -16 EURO ", -16},
	{" +99 bottles ", 99},
	{"++100", 100},
	{"--50", -50},
	{"007", 7}, // leading zeros
}

var negTests = []string{
	"15 April 2023", // multiple numbers, none is taken
	"No hits",       // no digits at all
	"",              // empty string
	"   ",           // only spaces
	"12.34",         // decimal number
	"--5-0",
	"1\u00002",                       // embedded NUL separates numbers -> two integers
	"verylong" + makeLongDigits(200), // will be out of int range
}

func TestSanitizeInt(t *testing.T) {
	t.Parallel()

	for _, tt := range posTests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			n, err := SanitizeInt(tt.input)
			if err != nil {
				t.Errorf("expected integer, got error: %v", err)
				return
			}
			if n != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, n)
			}
		})
	}

	for _, input := range negTests {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			_, err := SanitizeInt(input)
			if err == nil {
				t.Errorf("expected error, got nil for input %q", input)
			}
		})
	}
}
