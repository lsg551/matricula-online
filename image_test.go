package matricula

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lsg551/matricula-online/internal/replay"
)

func TestScraper_ImageMetadata(t *testing.T) {
	t.Parallel()
	srv := replay.New(t)
	s := testScraper(srv)

	meta, err := s.ImageMetadata(context.Background(), imageURL)
	if err != nil {
		t.Fatalf("ImageMetadata() failed: %v", err)
	}

	wantModified := time.Date(2006, time.January, 2, 15, 4, 5, 0, time.UTC)
	if !meta.LastModified.Equal(wantModified) {
		t.Errorf("LastModified = %v, want %v", meta.LastModified, wantModified)
	}
	if meta.ETag != `"hoebersdorf-0001"` {
		t.Errorf("ETag = %q, want %q", meta.ETag, `"hoebersdorf-0001"`)
	}
	if want := int64(len(replay.Body(t, imageURL))); meta.ContentLength != want {
		t.Errorf("ContentLength = %d, want %d", meta.ContentLength, want)
	}
}

func TestScraper_ImageMetadata_errors(t *testing.T) {
	t.Parallel()

	tests := []errCase{
		{
			name:    "unlisted image",
			url:     "https://data.matricula-online.eu/img/unlisted.jpg",
			wantErr: ErrHTTPStatus,
		},
		{
			name:    "malformed url",
			url:     "://not-a-url",
			wantSub: "create HTTP request",
		},
	}

	runErrCases(t, tests, func(t *testing.T, url string) error {
		meta, err := testScraper(replay.New(t)).ImageMetadata(context.Background(), url)
		if meta != (ImageMetadata{}) {
			t.Errorf("ImageMetadata() returned non-zero metadata on error: %+v", meta)
		}
		return err
	})
}

func TestScraper_ImageMetadata_contextCanceled(t *testing.T) {
	t.Parallel()
	s := testScraper(replay.New(t))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	meta, err := s.ImageMetadata(ctx, imageURL)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
	if meta != (ImageMetadata{}) {
		t.Errorf("returned non-zero metadata on cancelled context: %+v", meta)
	}
}
