package util

import (
	"fmt"
	"net/url"
)

// URLFilename tries to extract a filename from the given URL's last path
// segment. If no valid filename can be extracted, an error is returned.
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
	if filename == "" {
		return "", fmt.Errorf("no filename in url: %s", url.String())
	}

	return filename, nil
}
