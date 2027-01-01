package matricula

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/replay"
)

const registerURL = "https://data.matricula-online.eu/en/oesterreich/wien/hoebersdorf/01-01/?pg=1"

func TestScraper_ChurchRegisterSources(t *testing.T) {
	t.Parallel()
	srv := replay.New(t)
	s := testScraper(srv)

	want, err := extract.SourceURLs(document(t, registerURL).Selection)
	if err != nil {
		t.Fatalf("extract source urls: %v", err)
	}

	got, err := s.ChurchRegisterSources(context.Background(), registerURL)
	if err != nil {
		t.Fatalf("ChurchRegisterSources() failed: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ChurchRegisterSources() do not match extract.SourceURLs()")
	}
}

func TestScraper_ChurchRegisterSources_errors(t *testing.T) {
	t.Parallel()

	tests := []errCase{
		{
			name:    "invalid url host",
			url:     "https://example.com/en/oesterreich/wien/hoebersdorf/01-01/",
			wantErr: ErrInvalidURL,
			notErr:  ErrUnexpectedResource,
		},
		{
			name:    "wrong resource level",
			url:     "https://data.matricula-online.eu/sl/slovenia/maribor/braslovce/",
			wantErr: ErrUnexpectedResource,
			wantSub: "expected church register",
		},
		{
			name:    "unlisted url",
			url:     "https://data.matricula-online.eu/sl/slovenia/maribor/nonexistent/01/",
			wantErr: ErrHTTPStatus,
		},
	}

	runErrCases(t, tests, func(t *testing.T, url string) error {
		sources, err := testScraper(replay.New(t)).ChurchRegisterSources(context.Background(), url)
		if sources != nil {
			t.Errorf("ChurchRegisterSources() returned non-nil sources on error: %v", sources)
		}
		return err
	})
}

func TestScraper_ChurchRegisterSources_contextCanceled(t *testing.T) {
	t.Parallel()
	s := testScraper(replay.New(t))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	sources, err := s.ChurchRegisterSources(ctx, registerURL)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
	if sources != nil {
		t.Errorf("returned non-nil sources on cancelled context: %v", sources)
	}
}

func TestScraper_ChurchRegisterImages(t *testing.T) {
	t.Parallel()
	srv := replay.New(t)
	s := testScraper(srv)

	sources := []extract.ImageSource{{Label: "Einband", URL: imageURL}}
	want := replay.Body(t, imageURL)

	imgCh := s.ChurchRegisterImages(context.Background(), sources, WithConcurrency(1))

	var got []Image
	for img := range imgCh {
		got = append(got, img)
	}
	if len(got) != 1 {
		t.Fatalf("got %d images, want 1", len(got))
	}

	img := got[0]
	if img.Error != nil {
		t.Fatalf("unexpected error: %v", img.Error)
	}
	if img.Name != "Einband" {
		t.Errorf("Name = %q, want %q", img.Name, "Einband")
	}
	if img.ContentLength != int64(len(want)) {
		t.Errorf("ContentLength = %d, want %d", img.ContentLength, len(want))
	}

	body, err := io.ReadAll(img.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if err := img.Body.Close(); err != nil {
		t.Errorf("close body: %v", err)
	}
	if !bytes.Equal(body, want) {
		t.Errorf("body does not match the recorded image")
	}
}

func TestScraper_ChurchRegisterImages_error(t *testing.T) {
	t.Parallel()
	s := testScraper(replay.New(t))

	sources := []extract.ImageSource{{Label: "x", URL: "https://data.matricula-online.eu/img/unlisted.jpg"}}

	var got []Image
	for img := range s.ChurchRegisterImages(context.Background(), sources) {
		got = append(got, img)
	}
	if len(got) != 1 {
		t.Fatalf("got %d images, want 1", len(got))
	}
	if !errors.Is(got[0].Error, ErrHTTPStatus) {
		t.Errorf("Image.Error = %v, want errors.Is %v", got[0].Error, ErrHTTPStatus)
	}
}

func TestScraper_ChurchRegisterImages_contextCanceled(t *testing.T) {
	t.Parallel()
	s := testScraper(replay.New(t))

	sources := []extract.ImageSource{{Label: "a", URL: imageURL}}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	imgCh := s.ChurchRegisterImages(ctx, sources)
	select {
	case img, ok := <-imgCh:
		if ok {
			t.Errorf("expected the channel to close, got %+v", img)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ChurchRegisterImages did not close on a cancelled context")
	}
}

// imageTransport is an [http.RoundTripper] that stands in for the image host.
// Every request gets a response with an empty body. The transport records its
// requests and keeps track of the response bodies until they are closed.
type imageTransport struct {
	// missing lists URLs that are answered with 404 instead of 200. It is
	// filled before the first request and not changed afterwards.
	missing map[string]bool
	// rendezvous, when greater than zero, keeps that many requests inside
	// [imageTransport.RoundTrip] until all of them have arrived. A scraper
	// that downloads fewer images at the same time never gets past it.
	rendezvous int

	mu       sync.Mutex
	requests []string       // requested URLs, in arrival order
	inFlight int            // requests currently inside RoundTrip
	open     int            // response bodies handed out and not closed yet
	bodies   []*trackedBody // every response body handed out
	maxHeld  int            // highest number of in-flight requests plus open bodies

	arrived atomic.Int32  // requests that reached the rendezvous
	gate    chan struct{} // closed once the rendezvous count is reached
}

func newImageTransport(rendezvous int) *imageTransport {
	return &imageTransport{
		rendezvous: rendezvous,
		gate:       make(chan struct{}),
	}
}

func (tr *imageTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.mu.Lock()
	tr.requests = append(tr.requests, req.URL.String())
	tr.inFlight++
	tr.maxHeld = max(tr.maxHeld, tr.inFlight+tr.open)
	tr.mu.Unlock()

	if tr.rendezvous > 0 {
		if int(tr.arrived.Add(1)) == tr.rendezvous {
			close(tr.gate)
		}
		select {
		case <-tr.gate:
		case <-req.Context().Done():
			tr.mu.Lock()
			tr.inFlight--
			tr.mu.Unlock()
			return nil, req.Context().Err()
		}
	}

	body := &trackedBody{tr: tr}

	tr.mu.Lock()
	tr.inFlight--
	tr.open++
	tr.bodies = append(tr.bodies, body)
	tr.mu.Unlock()

	status := http.StatusOK
	if tr.missing[req.URL.String()] {
		status = http.StatusNotFound
	}

	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       body,
		Request:    req,
	}, nil
}

// waitOpen fails the test unless exactly n response bodies are open (handed
// out and not yet closed) within five seconds.
func (tr *imageTransport) waitOpen(t *testing.T, n int) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for {
		tr.mu.Lock()
		got := tr.open
		tr.mu.Unlock()
		if got == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d response bodies are open, want %d", got, n)
		}
		time.Sleep(time.Millisecond)
	}
}

// trackedBody is the empty response body of an [imageTransport] response.
type trackedBody struct {
	tr     *imageTransport
	closed bool
	closes int
}

func (b *trackedBody) Read(_ []byte) (int, error) { return 0, io.EOF }

func (b *trackedBody) Close() error {
	b.tr.mu.Lock()
	defer b.tr.mu.Unlock()

	b.closes++
	if !b.closed {
		b.closed = true
		b.tr.open--
	}
	return nil
}

// imageSources returns n image sources with distinct URLs.
func imageSources(n int) []extract.ImageSource {
	sources := make([]extract.ImageSource, n)
	for i := range sources {
		sources[i] = extract.ImageSource{
			Label: fmt.Sprintf("page %d", i),
			URL:   fmt.Sprintf("https://img.example.com/%d.jpg", i),
		}
	}
	return sources
}

// assertBodiesClosedOnce fails the test unless every response body handed out
// was closed exactly once: neither left open nor closed twice.
func (tr *imageTransport) assertBodiesClosedOnce(t *testing.T) {
	t.Helper()

	tr.mu.Lock()
	defer tr.mu.Unlock()

	for i, b := range tr.bodies {
		if b.closes != 1 {
			t.Errorf("response body %d closed %d times, want 1", i, b.closes)
		}
	}
}

// TestScraper_ChurchRegisterImages_concurrencyLimit checks that the scraper
// downloads as many images at the same time as allowed, and never holds more
// requests and open bodies than that.
func TestScraper_ChurchRegisterImages_concurrencyLimit(t *testing.T) {
	t.Parallel()

	const (
		concurrent = 3
		images     = 10
	)
	tr := newImageTransport(concurrent)
	s := NewScraper(WithHTTPClient(&http.Client{Transport: tr}))
	sources := imageSources(images)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	delivered := make([]int, images)
	for img := range s.ChurchRegisterImages(ctx, sources, WithConcurrency(concurrent)) {
		if img.Error != nil {
			t.Errorf("image %d: unexpected error: %v", img.Index, img.Error)
			continue
		}
		delivered[img.Index]++
		if err := img.Body.Close(); err != nil {
			t.Errorf("image %d: close body: %v", img.Index, err)
		}
	}

	for index, got := range delivered {
		if got != 1 {
			t.Errorf("image %d delivered %d times, want 1", index, got)
		}
	}
	if tr.maxHeld != concurrent {
		t.Errorf("max requests in flight plus open bodies = %d, want %d", tr.maxHeld, concurrent)
	}
	tr.assertBodiesClosedOnce(t)
}

// TestScraper_ChurchRegisterImages_cancelClosesUndelivered checks that images
// nobody receives are cleaned up once the caller cancels: their bodies are
// closed, the channel is closed and no further request is made.
func TestScraper_ChurchRegisterImages_cancelClosesUndelivered(t *testing.T) {
	t.Parallel()

	const concurrent = 3
	// The rendezvous makes the workers hold `concurrent` images at the same
	// time, each waiting for a receiver that never comes.
	tr := newImageTransport(concurrent)
	s := NewScraper(WithHTTPClient(&http.Client{Transport: tr}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	imgCh := s.ChurchRegisterImages(ctx, imageSources(8), WithConcurrency(concurrent))
	tr.waitOpen(t, concurrent)

	cancel()

	// Nobody receives, so the scraper has to close the bodies itself.
	tr.waitOpen(t, 0)
	select {
	case _, ok := <-imgCh:
		if ok {
			t.Error("received an image after cancelling")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ChurchRegisterImages did not close the channel after cancelling")
	}

	tr.mu.Lock()
	requests := len(tr.requests)
	tr.mu.Unlock()
	if requests != concurrent {
		t.Errorf("%d requests made, want %d: none may start after cancelling", requests, concurrent)
	}
	tr.assertBodiesClosedOnce(t)
}

// TestScraper_ChurchRegisterImages_deliversErrors checks that every image url
// yields exactly one result when downloads fail in between.
func TestScraper_ChurchRegisterImages_deliversErrors(t *testing.T) {
	t.Parallel()

	const (
		concurrent = 3
		images     = 6
	)
	sources := imageSources(images)

	tr := newImageTransport(0)
	tr.missing = make(map[string]bool)
	for i := 0; i < images; i += 2 {
		tr.missing[sources[i].URL] = true
	}
	s := NewScraper(WithHTTPClient(&http.Client{Transport: tr}))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	results := make(map[string]Image, images)
	for img := range s.ChurchRegisterImages(ctx, sources, WithConcurrency(concurrent)) {
		if _, dup := results[img.URL]; dup {
			t.Errorf("image %s delivered more than once", img.URL)
		}
		if img.Body != nil {
			img.Body.Close()
		}
		results[img.URL] = img
	}

	if len(results) != images {
		t.Fatalf("got %d images, want %d", len(results), images)
	}
	for _, source := range sources {
		img := results[source.URL]
		if tr.missing[source.URL] {
			if !errors.Is(img.Error, ErrHTTPStatus) {
				t.Errorf("missing image %s: error = %v, want errors.Is %v", source.URL, img.Error, ErrHTTPStatus)
			}
			if img.Body != nil {
				t.Errorf("missing image %s: got a body", source.URL)
			}
			continue
		}
		if img.Error != nil {
			t.Errorf("image %s: unexpected error: %v", source.URL, img.Error)
		}
	}
	tr.assertBodiesClosedOnce(t)
}

// TestScraper_ChurchRegisterImages_workerCount checks that the number of
// goroutines does not grow with the number of images: the scraper runs a
// fixed pool of workers, not one goroutine per image.
func TestScraper_ChurchRegisterImages_workerCount(t *testing.T) {
	t.Parallel()

	const (
		concurrent = 2
		images     = 200
	)
	tr := newImageTransport(0)
	s := NewScraper(WithHTTPClient(&http.Client{Transport: tr}))

	goroutines := runtime.NumGoroutine()
	imgCh := s.ChurchRegisterImages(t.Context(), imageSources(images), WithConcurrency(concurrent))

	// Receive `concurrent` images and keep their bodies open. All download
	// slots stay taken, so the scraper cannot work on the other images.
	for range concurrent {
		<-imgCh
	}

	// Allowed: one goroutine per held image, blocked on its next download
	// slot, and the goroutine that closes the channel.
	if grew := runtime.NumGoroutine() - goroutines; grew > images/4 {
		t.Errorf("%d goroutines started for %d images; the number must not grow with the images", grew, images)
	}
}
