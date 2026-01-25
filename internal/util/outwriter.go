package util

import (
	"io"
	"os"
)

// OutWriter returns an io.Writer for the given path or STDOUT if the path is
// "-". If the file already exists, it will be appended.
func OutWriter(path string) (io.Writer, error) {
	if path == "-" {
		return io.Writer(os.Stdout), nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return f, nil
}
