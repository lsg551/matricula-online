package util

import (
	"net/url"
	"testing"
)

func TestUrlFilenameSuccess(t *testing.T) {
	t.Parallel()

	cases := []struct {
		rawURL    string
		expected  string
		erroneous bool
	}{
		{"https://example.com/file.pdf", "file.pdf", false},
		{"https://example.com/path/to/file.txt", "file.txt", false},
		{"http://localhost:8080/a/b/c.png", "c.png", false},
		{"https://example.com/dir/...", "...", false},
	}

	for _, tc := range cases {
		u, err := url.Parse(tc.rawURL)
		if err != nil {
			t.Fatalf("parse url %q: %v", tc.rawURL, err)
		}
		got, err := URLFilename(*u)
		if tc.erroneous {
			if err == nil {
				t.Fatalf("expected error for %q, got none", tc.rawURL)
			}
			continue
		}
		if err != nil {
			t.Fatalf("unexpected error for %q: %v", tc.rawURL, err)
		}
		if got != tc.expected {
			t.Fatalf("UrlFilename(%q) = %q, want %q", tc.rawURL, got, tc.expected)
		}
	}
}

func TestUrlFilenameErrors(t *testing.T) {
	t.Parallel()

	cases := []string{
		"https://example.com/",
		"https://example.com/path/to/",
		"https://example.com",
		"http://localhost:8080/",
		"https://example.com/..",
		"https://example.com/dir/..",
		"https://example.com/a\\b",
		"https://example.com/dir/.",
	}

	for _, raw := range cases {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse url %q: %v", raw, err)
		}
		if _, err := URLFilename(*u); err == nil {
			t.Fatalf("expected error for %q, got none", raw)
		}
	}
}
