package ui

import "testing"

func TestPrettyBytes(t *testing.T) {

	// for binary (IEC units)
	tests := []struct {
		input    int64
		expected string
	}{
		{500, "500 B"},
		{1024, "1.0 KiB"},
		{1536, "1.5 KiB"},
		{1048576, "1.0 MiB"},
		{1572864, "1.5 MiB"},
		{1073741824, "1.0 GiB"},
		{1610612736, "1.5 GiB"},
	}

	for _, test := range tests {
		result := PrettyBytes(test.input, Binary)
		if result != test.expected {
			t.Errorf("PrettyBytes(%d, Binary) = %s; want %s", test.input, result, test.expected)
		}
	}

	// for decimal (SI units)
	tests = []struct {
		input    int64
		expected string
	}{
		{500, "500 B"},
		{1000, "1.0 kB"},
		{1500, "1.5 kB"},
		{1000000, "1.0 MB"},
		{1500000, "1.5 MB"},
		{1000000000, "1.0 GB"},
		{1500000000, "1.5 GB"},
	}

	for _, test := range tests {
		result := PrettyBytes(test.input, Decimal)
		if result != test.expected {
			t.Errorf("PrettyBytes(%d, Decimal) = %s; want %s", test.input, result, test.expected)
		}
	}
}
