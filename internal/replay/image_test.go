package replay

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"
)

func TestDownscale(t *testing.T) {
	t.Parallel()

	src := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for i := range src.Pix {
		src.Pix[i] = byte(i)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatalf("encode source: %v", err)
	}

	out, err := Downscale(buf.Bytes(), 100, 75)
	if err != nil {
		t.Fatalf("Downscale: %v", err)
	}

	img, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 100 || b.Dy() != 50 {
		t.Errorf("downscaled to %dx%d, want 100x50", b.Dx(), b.Dy())
	}

	// must be deterministic, or -update-images would churn
	out2, err := Downscale(buf.Bytes(), 100, 75)
	if err != nil {
		t.Fatalf("Downscale (2): %v", err)
	}
	if !bytes.Equal(out, out2) {
		t.Error("Downscale is not deterministic")
	}
}
