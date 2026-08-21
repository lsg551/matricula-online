package util

import (
	"fmt"
	"io"
	"os"
)

// WriteImage saves the given image data to disk at the specified path and
// returns the number of bytes written and an error if any.
func WriteImage(data io.Reader, path string) (int64, error) {
	// #nosec G304 - the path comes from Matricual and is composed from a
	// user-provided output dir and a filename sanitized by [util.URLFilename]
	// so it cannot traverse directories.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, fmt.Errorf("open file %q: %w", path, err)
	}
	defer f.Close()

	bytesWritten, err := io.Copy(f, data)
	if err != nil {
		return 0, fmt.Errorf("write file %q: %w", path, err)
	}

	return bytesWritten, nil
}
