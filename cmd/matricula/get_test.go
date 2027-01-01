package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/replay"
)

// Test_get runs the full `get` pipeline against the replay server. Only one of
// the register's images is recorded, so this also checks that a partial
// download keeps the images that succeeded, reports the failure and exits
// non-zero.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get(t *testing.T) {
	srv := replay.New(t)
	out := t.TempDir()

	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "get", "-o", out, registerURL}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want an incomplete-download error")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero (partial download)", exit)
	}
	if !strings.Contains(err.Error(), "download incomplete") {
		t.Errorf("run() error = %v, want it to mention the incomplete download", err)
	}

	// the summary reports the failures that happened
	if got := stdout.String(); !strings.Contains(got, "Images failed:") || !strings.Contains(got, "Images succeeded: 1") {
		t.Errorf("summary does not report successes/failures:\n%s", got)
	}
	// no register failed to be read, so that note must be absent
	if got := stdout.String(); strings.Contains(got, "failed to fetch sources") {
		t.Errorf("summary wrongly reports unreadable registers:\n%s", got)
	}

	// --output is a root prefix: the register hierarchy is kept below it
	want := replay.Body(t, imageURL)
	path := filepath.Join(out, "oesterreich", "wien", "hoebersdorf", "01-01", filepath.Base(imageURL))
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read downloaded image %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("downloaded image does not match the recorded image")
	}

	// it must not be written flat into the output dir
	if _, err := os.Stat(filepath.Join(out, filepath.Base(imageURL))); !os.IsNotExist(err) {
		t.Errorf("image was written flat into the output dir; want it under the register hierarchy")
	}

	// stderr is not a terminal in tests: progress is silent, and in particular
	// must not leak carriage returns or raw colour markup (the old bug)
	assertNoProgressNoise(t, stderr.String())
}

// assertNoProgressNoise checks that nothing meant for a terminal ended up in a
// piped/logged stream.
func assertNoProgressNoise(t *testing.T, s string) {
	t.Helper()
	if strings.ContainsRune(s, '\r') {
		t.Errorf("stderr contains carriage returns: %q", s)
	}
	for _, markup := range []string{"[cyan]", "[reset]", "[green]"} {
		if strings.Contains(s, markup) {
			t.Errorf("stderr contains raw colour markup %q: %q", markup, s)
		}
	}
}

// Test_get_progressFlag checks the --progress / --no-progress handling on a
// non-terminal stream: forced progress is line-oriented, --no-progress is
// silent.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_progressFlag(t *testing.T) {
	tests := []struct {
		name     string
		flag     string
		wantSeen bool // progress lines expected in stderr
	}{
		{name: "forced", flag: "--progress", wantSeen: true},
		{name: "disabled", flag: "--no-progress", wantSeen: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := replay.New(t)
			ctx := withReplayScraper(t.Context(), srv)

			var stdin, stdout, stderr bytes.Buffer
			args := []string{"matricula", "get", "-o", t.TempDir(), tt.flag, registerURL}
			_, err := run(ctx, args, &stdin, &stdout, &stderr)
			// the download is partial (only one image is recorded), but flag
			// parsing itself must not fail
			if err != nil && strings.Contains(err.Error(), "cannot set both") {
				t.Fatalf("%s: flag parsing failed: %v", tt.flag, err)
			}

			assertNoProgressNoise(t, stderr.String())

			seen := strings.Contains(stderr.String(), "processed")
			if seen != tt.wantSeen {
				t.Errorf("%s: progress lines seen = %v, want %v\nstderr:\n%s", tt.flag, seen, tt.wantSeen, stderr.String())
			}
			// Failed images are still processed: the progress must reach its
			// total instead of stalling at the successful downloads.
			if tt.wantSeen && !strings.Contains(stderr.String(), "62/62 processed") {
				t.Errorf("progress does not count failed images as processed:\n%s", stderr.String())
			}
		})
	}
}

// Test_get_noStats checks that --no-stats suppresses the numbers but still
// reports completion and where the files were saved.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_noStats(t *testing.T) {
	srv := replay.New(t)
	out := t.TempDir()
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	args := []string{"matricula", "get", "-o", out, "--no-stats", registerURL}
	_, _ = run(ctx, args, &stdin, &stdout, &stderr)

	got := stdout.String()
	for _, want := range []string{"Download of 1 church register completed", "Images have been saved to"} {
		if !strings.Contains(got, want) {
			t.Errorf("output does not contain %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"Images requested:", "Images succeeded:", "Elapsed time:"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("output contains stat %q despite --no-stats:\n%s", unwanted, got)
		}
	}
}

// Test_get_defersFailures checks that per-image failures are reported after the
// progress line has closed. While progress is live, log lines would be
// overwritten by its redraw.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_defersFailures(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	// --progress forces line mode, so progress and failures share stderr
	args := []string{"matricula", "get", "-o", t.TempDir(), "--progress", registerURL}
	_, _ = run(ctx, args, &stdin, &stdout, &stderr)

	got := stderr.String()
	lastProgress := strings.LastIndex(got, "processed")
	firstFailure := strings.Index(got, "download image")
	if lastProgress < 0 {
		t.Fatalf("no progress output found:\n%s", got)
	}
	if firstFailure < 0 {
		t.Fatalf("no failure output found:\n%s", got)
	}
	if firstFailure < lastProgress {
		t.Errorf("failures were printed while progress was live:\n%s", got)
	}
}

// Test_get_cancelledWording checks that an interrupted run says so in the
// summary header (not as a separate line), still prints the partial stats, and
// exits with the shell convention code for an interrupted process.
// main keeps printing its generic cancellation message.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_cancelledWording(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	runCtx, cancel := context.WithCancel(ctx)
	cancel() // cancel before the run starts

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(runCtx, []string{"matricula", "get", "-o", t.TempDir(), registerURL}, &stdin, &stdout, &stderr)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("run() error = %v, want context.Canceled", err)
	}
	if exit != exitCodeInterrupted {
		t.Errorf("run() exit = %d, want %d", exit, exitCodeInterrupted)
	}

	got := stdout.String()
	if !strings.Contains(got, "church register cancelled") {
		t.Errorf("summary does not say 'cancelled':\n%s", got)
	}
	if strings.Contains(got, "completed") {
		t.Errorf("cancelled run claims completion:\n%s", got)
	}
	if !strings.Contains(got, "Images requested:") {
		t.Errorf("partial stats missing:\n%s", got)
	}
}

// Test_get_unreadableRegister covers a church register whose image sources
// cannot be fetched at all: the summary must say so and the run must fail.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_unreadableRegister(t *testing.T) {
	srv := replay.New(t)
	out := t.TempDir()
	ctx := withReplayScraper(t.Context(), srv)

	// valid register URL, but no cassette exists for it (404)
	unreadable := "https://data.matricula-online.eu/sl/slovenia/maribor/nonexistent/01/"

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "get", "-o", out, unreadable}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want an incomplete-download error")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero", exit)
	}
	if want := "1 church register could not be read"; !strings.Contains(err.Error(), want) {
		t.Errorf("run() error = %v, want it to contain %q", err, want)
	}

	if got := stdout.String(); !strings.Contains(got, "(1 failed to fetch sources)") {
		t.Errorf("summary does not report the unreadable register:\n%s", got)
	}

	// the failure is also reported to the user as it happens
	if got := stderr.String(); !strings.Contains(got, "fetch source urls") {
		t.Errorf("stderr does not report the source-fetch failure:\n%s", got)
	}

	// nothing was written
	files, err := os.ReadDir(out)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(files) != 0 {
		t.Errorf("expected no files, got %d entries", len(files))
	}
}

// Test_incompleteError covers the exit-status decision, including the
// all-succeeded case that the replay-based tests cannot reach.
func Test_incompleteError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		registers uint64
		images    uint64
		wantSub   string // empty means no error
	}{
		{name: "all succeeded", wantSub: ""},
		{name: "one image failed", images: 1, wantSub: "1 image failed"},
		{name: "many images failed", images: 3, wantSub: "3 images failed"},
		{name: "one register unreadable", registers: 1, wantSub: "1 church register could not be read"},
		{
			name:      "both",
			registers: 2,
			images:    5,
			wantSub:   "2 church registers could not be read, 5 images failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stats := &imageDownloadStats{}
			stats.registersFailed.Store(tt.registers)
			stats.failed.Store(tt.images)

			err := incompleteError(stats)
			if tt.wantSub == "" {
				if err != nil {
					t.Fatalf("incompleteError() = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("incompleteError() = nil, want an error")
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Errorf("incompleteError() = %v, want it to contain %q", err, tt.wantSub)
			}
		})
	}
}

// Test_handleImageResult_emptyBody checks that an empty image is a failure and
// does not count as a success.
func Test_handleImageResult_emptyBody(t *testing.T) {
	t.Parallel()

	register, err := matricula.NewURL(registerURL)
	if err != nil {
		t.Fatalf("parse register url: %v", err)
	}

	img := matricula.Image{
		Name: "image.jpg",
		URL:  "https://example.com/images/image.jpg",
		Body: io.NopCloser(strings.NewReader("")),
	}
	stats := &imageDownloadStats{}

	if err := handleImageResult(register, img, t.TempDir(), stats, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("handleImageResult accepted an empty body")
	}
	if got := stats.succeeded.Load(); got != 0 {
		t.Errorf("succeeded = %d, want 0", got)
	}
	if got := stats.failed.Load(); got != 1 {
		t.Errorf("failed = %d, want 1", got)
	}
}

// Test_get_duplicateURLs checks that passing the same church register twice
// (with different query parameters) downloads it once and warns about it.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_duplicateURLs(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	const bare = "https://data.matricula-online.eu/en/oesterreich/wien/hoebersdorf/01-01/"

	var stdin, stdout, stderr bytes.Buffer
	args := []string{"matricula", "get", "-o", t.TempDir(), registerURL, bare}
	_, _ = run(ctx, args, &stdin, &stdout, &stderr)

	if got := stderr.String(); !strings.Contains(got, "ignoring 1 duplicate url") {
		t.Errorf("stderr does not warn about the duplicate url:\n%s", got)
	}
	if got := stdout.String(); !strings.Contains(got, "Download of 1 church register") {
		t.Errorf("summary does not use the deduplicated count:\n%s", got)
	}
}

// Test_get_stdinArg checks that the argument "-" stands for the urls read
// from standard input: "get -" downloads what "get <url>" downloads, and "-"
// may stand next to url arguments. When neither side provides a url, get
// fails before its first request.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_stdinArg(t *testing.T) {
	tests := []struct {
		name  string
		args  []string // url arguments of get
		stdin string
		// wantErr is text the returned error must contain. Empty: the run
		// downloads. It still fails, because only one image of the register
		// is recorded.
		wantErr    string
		wantStdout string
		wantStderr string
	}{
		{
			name:       `"-" alone`,
			args:       []string{"-"},
			stdin:      registerURL + "\n",
			wantStdout: "Images succeeded: 1",
		},
		{
			name:       `"-" next to a url argument`,
			args:       []string{registerURL, "-"},
			stdin:      registerURL + "\n",
			wantStdout: "Download of 1 church register",
			wantStderr: "ignoring 1 duplicate url",
		},
		{
			name:    `"-" without urls on standard input`,
			args:    []string{"-"},
			wantErr: "no input urls provided via arguments or stdin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := replay.New(t)
			out := t.TempDir()
			ctx := withReplayScraper(t.Context(), srv)

			var stdin, stdout, stderr bytes.Buffer
			stdin.WriteString(tt.stdin)
			args := append([]string{"matricula", "get", "-o", out}, tt.args...)
			exit, err := run(ctx, args, &stdin, &stdout, &stderr)

			if exit != 1 {
				t.Errorf("run() exit = %d, want 1", exit)
			}
			if err == nil {
				t.Error("run() error = nil, want an error")
			}

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("run() error = %v, want it to contain %q", err, tt.wantErr)
				}
				if got := stdout.String(); got != "" {
					t.Errorf("run() printed a summary although no url was given:\n%s", got)
				}
				if requests := srv.Requests(); len(requests) != 0 {
					t.Errorf("run() made %d request(s), although no url was given:\n%s",
						len(requests), strings.Join(requests, "\n"))
				}
				return
			}

			if want := tt.wantStdout; !strings.Contains(stdout.String(), want) {
				t.Errorf("stdout does not contain %q:\n%s", want, stdout.String())
			}
			if want := tt.wantStderr; !strings.Contains(stderr.String(), want) {
				t.Errorf("stderr does not contain %q:\n%s", want, stderr.String())
			}
			path := filepath.Join(out, "oesterreich", "wien", "hoebersdorf", "01-01", filepath.Base(imageURL))
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read the image below %s: %v", out, err)
			}
			if want := replay.Body(t, imageURL); !bytes.Equal(got, want) {
				t.Errorf("the saved image does not match the recorded image")
			}
			if requests := srv.Requests(); len(requests) == 0 {
				t.Error("run() made no request, although a url was given")
			}
		})
	}
}

// imageWriterCounter is an [http.RoundTripper] that counts the goroutines
// saving images while [get] runs. While the last requests are answered, it
// reads the number from the goroutine stacks and keeps the highest count.
type imageWriterCounter struct {
	next    http.RoundTripper
	writers *regexp.Regexp // matches a stack frame of a goroutine started by get
	// requests is the number of requests get is expected to make. By the
	// time the last ones are answered, every image writer has started and
	// none has finished.
	requests int
	stack    []byte // scratch space for the goroutine stacks, reused

	mu       sync.Mutex
	answered int
	max      int
}

func (c *imageWriterCounter) RoundTrip(req *http.Request) (*http.Response, error) {
	// Give get time to start all its image writers before they are counted.
	time.Sleep(5 * time.Millisecond)
	resp, err := c.next.RoundTrip(req)

	c.mu.Lock()
	defer c.mu.Unlock()
	c.answered++
	if c.answered > c.requests-5 {
		n := runtime.Stack(c.stack, true)
		c.max = max(c.max, len(c.writers.FindAllString(string(c.stack[:n]), -1)))
	}
	return resp, err
}

// Test_get_imageWriters checks that get starts only as many goroutines to save
// images as it can use: the smaller of --parallel and the number of images in
// the register.
//
//nolint:paralleltest // run() uses process-wide CLI writers; also counts goroutines of this process
func Test_get_imageWriters(t *testing.T) {
	srv := replay.New(t)
	sources, err := extract.SourceURLs(fixtureDoc(t, registerURL).Selection)
	if err != nil {
		t.Fatalf("extract source urls: %v", err)
	}

	// A goroutine started by get runs one of get's closures, so its stack
	// contains a frame that is named after get.
	getFunc := runtime.FuncForPC(reflect.ValueOf(get).Pointer()).Name()
	writers := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(getFunc) + `\.func\d+\(`)

	for _, limit := range []int{255, 8} {
		t.Run(fmt.Sprintf("parallel %d", limit), func(t *testing.T) {
			// One request for the register page, then one per image. The
			// stacks of a few hundred goroutines fit comfortably.
			counter := &imageWriterCounter{
				next:     srv.Client().Transport,
				writers:  writers,
				requests: 1 + len(sources),
				stack:    make([]byte, 2<<20),
			}
			factory := scraperFactory(func(opts ...matricula.ScraperOption) *matricula.Scraper {
				opts = append(opts,
					matricula.WithBaseURL(srv.URL),
					matricula.WithHTTPClient(&http.Client{Transport: counter}),
				)
				return matricula.NewScraper(opts...)
			})
			ctx := context.WithValue(t.Context(), scraperFactoryKey{}, factory)

			var stdin, stdout, stderr bytes.Buffer
			args := []string{
				"matricula", "get", "-o", t.TempDir(), "--no-progress",
				"-p", strconv.Itoa(limit), registerURL,
			}
			// Only one image of the register is recorded, so the download is
			// incomplete. That does not matter for the number of writers.
			if _, err := run(ctx, args, &stdin, &stdout, &stderr); err == nil {
				t.Fatal("run() succeeded unexpectedly, want an incomplete-download error")
			}

			want := min(limit, len(sources))
			if counter.max != want {
				t.Errorf("got %d image writers for %d images and --parallel %d, want %d",
					counter.max, len(sources), limit, want)
			}
		})
	}
}

// listDir returns the names of the entries of dir, in the order [os.ReadDir]
// gives them.
func listDir(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// probeFiles returns the files below dir that [checkWritable] creates to test
// a location. A run must not leave any of them behind.
func probeFiles(t *testing.T, dir string) []string {
	t.Helper()

	var found []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), probeFilePrefix) {
			found = append(found, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return found
}

// Test_get_unwritableOutput checks that get refuses an output location where
// no image can be saved before it makes any request, and that the refused run
// leaves the location as it was.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_unwritableOutput(t *testing.T) {
	tests := []struct {
		name   string
		output func(t *testing.T, base string) string // returns the output location
		skip   func(t *testing.T)                     // nil: the case runs everywhere
	}{
		{
			name: "below a regular file",
			output: func(t *testing.T, base string) string {
				file := filepath.Join(base, "file")
				if err := os.WriteFile(file, []byte("not a directory"), 0o600); err != nil {
					t.Fatalf("create %s: %v", file, err)
				}
				return filepath.Join(file, "sub")
			},
		},
		{
			name: "in a directory without write permission",
			output: func(t *testing.T, base string) string {
				dir := filepath.Join(base, "locked")
				if err := os.Mkdir(dir, 0o500); err != nil {
					t.Fatalf("create %s: %v", dir, err)
				}
				t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
				return filepath.Join(dir, "sub")
			},
			skip: func(t *testing.T) {
				if runtime.GOOS == "windows" {
					t.Skip("directory permissions are not enforced on Windows")
				}
				if os.Geteuid() == 0 {
					t.Skip("root may write to any directory")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.skip != nil {
				tt.skip(t)
			}
			base := t.TempDir()
			out := tt.output(t, base)
			before := listDir(t, base)

			srv := replay.New(t)
			ctx := withReplayScraper(t.Context(), srv)

			var stdin, stdout, stderr bytes.Buffer
			exit, err := run(ctx, []string{"matricula", "get", "-o", out, registerURL}, &stdin, &stdout, &stderr)

			if exit != 1 {
				t.Errorf("run() exit = %d, want 1", exit)
			}
			if err == nil || !strings.Contains(err.Error(), "cannot save images to") {
				t.Errorf("run() error = %v, want it to say that images cannot be saved", err)
			}
			if got := stdout.String(); got != "" {
				t.Errorf("run() printed a summary although nothing was downloaded:\n%s", got)
			}
			if requests := srv.Requests(); len(requests) != 0 {
				t.Errorf("run() made %d request(s) before it refused the output location, want 0:\n%s",
					len(requests), strings.Join(requests, "\n"))
			}
			if got := listDir(t, base); !reflect.DeepEqual(got, before) {
				t.Errorf("the run changed %s:\n before: %v\n after:  %v", base, before, got)
			}
		})
	}
}

// Test_get_outputLocation checks that get accepts an output location that
// exists and one that does not exist yet, saves the image below it in both
// cases, and leaves nothing else behind there.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_outputLocation(t *testing.T) {
	tests := []struct {
		name     string
		existing bool // the output location exists before the run
	}{
		{name: "existing directory", existing: true},
		{name: "missing directories", existing: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := t.TempDir()
			out := filepath.Join(base, "new", "directories")
			if tt.existing {
				out = filepath.Join(base, "existing")
				if err := os.Mkdir(out, 0o700); err != nil {
					t.Fatalf("create %s: %v", out, err)
				}
			}

			srv := replay.New(t)
			ctx := withReplayScraper(t.Context(), srv)

			var stdin, stdout, stderr bytes.Buffer
			_, _ = run(ctx, []string{"matricula", "get", "-o", out, registerURL}, &stdin, &stdout, &stderr)

			path := filepath.Join(out, "oesterreich", "wien", "hoebersdorf", "01-01", filepath.Base(imageURL))
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read the image below %s: %v", out, err)
			}
			if want := replay.Body(t, imageURL); !bytes.Equal(got, want) {
				t.Errorf("the saved image does not match the recorded image")
			}
			if left := probeFiles(t, base); len(left) > 0 {
				t.Errorf("checking the output location left files behind: %v", left)
			}
		})
	}
}
