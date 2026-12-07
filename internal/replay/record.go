package replay

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Downscaling parameters applied by [UpdateImages].
const (
	imageMaxDim  = 512
	imageQuality = 75
)

// Update re-fetches the bodies of all non-image cassettes from their upstream
// URL and rewrites them. Image cassettes are left untouched (see
// [UpdateImages]).
func Update() error { return update(false) }

// UpdateImages re-fetches the bodies of all image cassettes, downscales them
// and rewrites them. Non-image cassettes are left untouched.
func UpdateImages() error { return update(true) }

// update refreshes cassette bodies, restricted to image (images==true) or
// non-image (images==false) cassettes.
func update(images bool) error {
	cs, err := cassettes()
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 60 * time.Second}
	for _, c := range cs {
		if c.BodyFile == "" {
			continue
		}
		isImage := strings.HasPrefix(c.ContentType, "image/")
		if isImage != images {
			continue
		}

		body, err := fetch(client, c.URL)
		if err != nil {
			return fmt.Errorf("fetch %s: %w", c.URL, err)
		}
		if isImage {
			if body, err = Downscale(body, imageMaxDim, imageQuality); err != nil {
				return fmt.Errorf("downscale %s: %w", c.URL, err)
			}
		}

		path := filepath.Join(testdataDir(), c.BodyFile)
		if err := os.WriteFile(path, body, 0o600); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
		fmt.Printf("updated %s (%d bytes)\n", path, len(body))
	}
	return nil
}

// fetch performs a GET and returns the response body, requiring HTTP 200. The
// cassette's method only affects replay, not recording: bodies are always
// fetched with GET (a HEAD cassette shares the GET cassette's body).
func fetch(client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &HTTPError{StatusCode: resp.StatusCode}
	}
	return io.ReadAll(resp.Body)
}

// HTTPError is a non-200 response during recording.
type HTTPError struct{ StatusCode int }

func (e *HTTPError) Error() string { return fmt.Sprintf("http status %d", e.StatusCode) }

// testdataDir returns the on-disk testdata directory of this package, resolved
// from the source file so the recorder works from any working directory.
func testdataDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata")
}
