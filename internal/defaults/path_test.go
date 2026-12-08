package defaults

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online"
)

func mustURL(t *testing.T, s string) matricula.URL {
	t.Helper()
	u, err := matricula.NewURL(s)
	if err != nil {
		t.Fatalf("NewURL(%q): %v", s, err)
	}
	return u
}

func TestImageSubdirectory(t *testing.T) {
	t.Parallel()

	register := mustURL(t, "https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/")

	tests := []struct {
		name     string
		register matricula.URL
		prefixes []string
		want     string
		wantErr  bool
	}{
		{
			name:     "register without prefix",
			register: register,
			want:     filepath.Join("deutschland", "dresden", "chemnitz", "02"),
		},
		{
			name:     "register with prefix",
			register: register,
			prefixes: []string{"matricula-online"},
			want:     filepath.Join("matricula-online", "deutschland", "dresden", "chemnitz", "02"),
		},
		{
			name:     "parish is not a register",
			register: mustURL(t, "https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/"),
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ImageSubdirectory(tt.register, tt.prefixes...)
			if tt.wantErr {
				if err == nil {
					t.Fatal("ImageSubdirectory() succeeded unexpectedly")
				}
				return
			}
			if err != nil {
				t.Fatalf("ImageSubdirectory() error: %v", err)
			}
			if got != tt.want {
				t.Errorf("ImageSubdirectory() = %q, want %q", got, tt.want)
			}
		})
	}
}

func hashName(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return fmt.Sprintf("%x", sum[:8])
}

func TestImageFilename(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		img  matricula.Image
		want string
	}{
		{
			name: "url basename",
			img:  matricula.Image{URL: "https://host/path/Hoebersdorf_01-01_0001.jpg"},
			want: "Hoebersdorf_01-01_0001.jpg",
		},
		{
			name: "fallback uses jpeg extension",
			img: matricula.Image{
				URL:             "https://host/path/",
				ResponseHeaders: http.Header{"Content-Type": {"image/jpeg"}},
			},
			want: hashName("https://host/path/") + ".jpg",
		},
		{
			name: "fallback uses png extension",
			img: matricula.Image{
				URL:             "https://host/path/",
				ResponseHeaders: http.Header{"Content-Type": {"image/png"}},
			},
			want: hashName("https://host/path/") + ".png",
		},
		{
			name: "fallback defaults to jpg",
			img:  matricula.Image{URL: "https://host/path/"},
			want: hashName("https://host/path/") + ".jpg",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			img := tt.img
			got, err := ImageFilename(&img)
			if err != nil {
				t.Fatalf("ImageFilename() error: %v", err)
			}
			if got != tt.want {
				t.Errorf("ImageFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestImageStorageLocation(t *testing.T) {
	t.Parallel()

	t.Run("register", func(t *testing.T) {
		t.Parallel()
		register := mustURL(t, "https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/")
		img := &matricula.Image{URL: "https://host/path/page.jpg"}

		got, err := ImageStorageLocation(register, img, "matricula-online")
		if err != nil {
			t.Fatalf("ImageStorageLocation() error: %v", err)
		}
		if !filepath.IsAbs(got) {
			t.Errorf("ImageStorageLocation() = %q, want an absolute path", got)
		}
		want := filepath.Join("matricula-online", "deutschland", "dresden", "chemnitz", "02", "page.jpg")
		if !strings.HasSuffix(got, want) {
			t.Errorf("ImageStorageLocation() = %q, want suffix %q", got, want)
		}
	})

	t.Run("absolute prefix", func(t *testing.T) {
		t.Parallel()
		register := mustURL(t, "https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/")
		img := &matricula.Image{URL: "https://host/path/page.jpg"}
		abs := t.TempDir()

		got, err := ImageStorageLocation(register, img, abs)
		if err != nil {
			t.Fatalf("ImageStorageLocation() error: %v", err)
		}
		want := filepath.Join(abs, "deutschland", "dresden", "chemnitz", "02", "page.jpg")
		if got != want {
			t.Errorf("ImageStorageLocation() = %q, want %q (absolute prefix must be honoured)", got, want)
		}
	})

	t.Run("parish url errors", func(t *testing.T) {
		t.Parallel()
		register := mustURL(t, "https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/")
		img := &matricula.Image{URL: "https://host/path/page.jpg"}

		if _, err := ImageStorageLocation(register, img, "matricula-online"); err == nil {
			t.Error("ImageStorageLocation() succeeded unexpectedly")
		}
	})
}
