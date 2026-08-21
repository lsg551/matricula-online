package util

import (
	"fmt"
	"net/url"
	"strings"
)

// URLFilename tries to extract a filename from the given URL's last path
// segment. If no valid filename can be extracted, an error is returned.
//
// The returned filename is a safe, single path element: it is never "." or
// ".." and never contains a path separator, so it cannot escape the directory
// it is later joined into.
//
// Example:
//
//	URLFilename("https://example.com/file.pdf")
//	"file.pdf"
func URLFilename(url url.URL) (string, error) {
	segments := url.Path
	if segments == "" || segments[len(segments)-1] == '/' {
		return "", fmt.Errorf("no filename in url: %s", url.String())
	}

	lastSlash := -1
	for i := len(segments) - 1; i >= 0; i-- {
		if segments[i] == '/' {
			lastSlash = i
			break
		}
	}

	filename := segments[lastSlash+1:]
	if err := validFilename(filename); err != nil {
		return "", fmt.Errorf("unsafe filename %q in url: %w", filename, err)
	}

	return filename, nil
}

// validFilename reports whether name is a safe, single path element: not "."
// or ".." and containing no platform path separator. This prevents a filename
// derived from a remote URL from escaping the directory it is joined into.
//
// Both "/" and "\" are rejected so that the check holds on Windows, where "\"
// is also a path separator.
func validFilename(name string) error {
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("name is a relative path segment")
	}
	if strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("name contains a path separator")
	}
	return nil
}
