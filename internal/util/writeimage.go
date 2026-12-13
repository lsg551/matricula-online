package util

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// WriteImage saves the given image data to disk at the specified path and
// returns the number of bytes written and an error if any.
//
// The data is written atomically to a temporary file in the same directory and
// renamed into place only after it was written completely. An empty body is an
// error; no file is created.
func WriteImage(data io.Reader, path string) (int64, error) {
	dir := filepath.Dir(path)
	// #nosec G304 - only the base name is used as the pattern; it comes from
	// Matricula and is sanitized by [util.URLFilename], and the directory is the
	// user-provided output directory.
	f, err := os.CreateTemp(dir, filepath.Base(path)+".part-*")
	if err != nil {
		return 0, fmt.Errorf("create temp file in %q: %w", dir, err)
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()

	bytesWritten, err := io.Copy(f, data)
	if closeErr := f.Close(); closeErr != nil && err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, fmt.Errorf("write file %q: %w", path, err)
	}
	if bytesWritten == 0 {
		return 0, fmt.Errorf("write file %q: no data", path)
	}

	if err := os.Rename(tmp, path); err != nil {
		return 0, fmt.Errorf("rename temp file to %q: %w", path, err)
	}

	return bytesWritten, nil
}
