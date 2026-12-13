//go:build demo

// NOTE: Demo tests are excluded from normal runs. They drive the real `get`
// command against a fake upstream that throttles and fails, so the reporting
// can be inspected by a human:
//
//	go test -count=1 -tags demo ./cmd -run TestDemoRetryReporting -v
//
// Note: under `go test` stderr is a pipe, so the CLI takes its non-tty path and
// prints line-oriented progress (--progress) instead of an animated bar. For the
// bar itself see internal/ui's TestDemoProgress.

package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/replay"
)

// TestDemoRetryReporting runs `get` against a fake upstream that:
//   - throttles every image and the register page once, then serves the ones
//     that exist,
//   - fails the remaining images with 404.
//
// Throttling uses 429 with "Retry-After: 1" so the demo finishes in seconds.
// Upstream uses 403 instead; the 403 retry path is covered by the
// internal/httpclient tests, which use tiny backoffs.
func TestDemoRetryReporting(t *testing.T) {
	const (
		registerURL = "https://data.matricula-online.eu/en/oesterreich/wien/hoebersdorf/01-01/?pg=1"
		imageURL    = "http://hosted-images.matricula-online.eu/images/matricula/NAS_Matricula_Online/Hoebersdorf/Hoebersdorf_01-01/Hoebersdorf_01-01_1784_1807_9936_01-Einband_0001.jpg"
	)

	var (
		mu       sync.Mutex
		attempts = map[string]int{}
	)
	count := func(key string) int {
		mu.Lock()
		defer mu.Unlock()
		attempts[key]++
		return attempts[key]
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		throttle := func(w http.ResponseWriter) {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "slow down", http.StatusTooManyRequests)
		}

		if strings.HasSuffix(r.URL.Path, "/hoebersdorf/01-01/") {
			if count("page") == 1 {
				throttle(w)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(replay.Body(t, registerURL))
			return
		}

		// Every image: throttle once, then serve; a few always fail.
		key := r.URL.Path
		if count(key) == 1 {
			throttle(w)
			return
		}
		if !strings.Contains(key, "Einband_0001") && !strings.Contains(key, "Einband_0002") {
			http.NotFound(w, r)
			return
		}
		body := replay.Body(t, imageURL)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	factory := scraperFactory(func(opts ...matricula.ScraperOption) *matricula.Scraper {
		// get() supplies its own instrumented client; only redirect its requests.
		opts = append(opts, matricula.WithBaseURL(srv.URL))
		return matricula.NewScraper(opts...)
	})
	ctx := context.WithValue(t.Context(), scraperFactoryKey{}, factory)

	// Real stderr, so colour and the interactive progress bar behave as in
	// production. This also means the demo prints live while it runs. stdout is
	// captured so the summary can be asserted.
	var stdout bytes.Buffer
	exit, err := run(ctx, []string{
		"matricula", "get", "-o", t.TempDir(), "--progress", registerURL,
	}, os.Stdin, &stdout, os.Stderr)

	t.Logf("exit=%d error=%v\n%s", exit, err, stdout.String())

	if exit == 0 {
		t.Error("exit = 0, want non-zero for a partial download")
	}
	if err == nil {
		t.Error("error = nil, want an incomplete-download error")
	}
	for _, want := range []string{"Images succeeded: 2", "completed with errors"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("summary does not contain %q:\n%s", want, stdout.String())
		}
	}
	if !regexp.MustCompile(`Images failed:\s+60`).MatchString(stdout.String()) {
		t.Errorf("summary does not report 60 failed images:\n%s", stdout.String())
	}
}
