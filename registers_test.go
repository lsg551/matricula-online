package matricula

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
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
		},
		{
			name:    "wrong resource level",
			url:     "https://data.matricula-online.eu/sl/slovenia/maribor/braslovce/",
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
