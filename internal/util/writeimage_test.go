package util

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

// noPartialFiles asserts that WriteImage left no temporary files behind.
func noPartialFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %q: %v", dir, err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".part-") {
			t.Errorf("left a partial file behind: %s", e.Name())
		}
	}
}

func TestWriteImage(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "image.jpg")

	n, err := WriteImage(strings.NewReader("image data"), path)
	if err != nil {
		t.Fatalf("WriteImage: %v", err)
	}
	if want := int64(len("image data")); n != want {
		t.Errorf("WriteImage wrote %d bytes, want %d", n, want)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read image: %v", err)
	}
	if string(got) != "image data" {
		t.Errorf("image content = %q, want %q", got, "image data")
	}
	noPartialFiles(t, dir)
}

func TestWriteImage_overwrites(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "image.jpg")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := WriteImage(strings.NewReader("new"), path); err != nil {
		t.Fatalf("WriteImage: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Errorf("image content = %q, want %q", got, "new")
	}
	noPartialFiles(t, dir)
}

// TestWriteImage_writeError checks that a failed write leaves neither the
// target file nor a partial file behind.
func TestWriteImage_writeError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "image.jpg")

	boom := errors.New("connection reset")
	_, err := WriteImage(iotest.ErrReader(boom), path)
	if !errors.Is(err, boom) {
		t.Fatalf("WriteImage error = %v, want it to wrap %v", err, boom)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("target file exists after a failed write: %v", err)
	}
	noPartialFiles(t, dir)
}

// TestWriteImage_empty checks that an empty body is an error and creates no
// file.
func TestWriteImage_empty(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "image.jpg")

	if _, err := WriteImage(strings.NewReader(""), path); err == nil {
		t.Fatal("WriteImage accepted an empty body")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("target file exists after an empty write: %v", err)
	}
	noPartialFiles(t, dir)
}
