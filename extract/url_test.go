package extract

import (
	"errors"
	"testing"
)

// TestResolveURL covers the URL-resolution rules the goldens cannot express:
// links resolve against the canonical site, traversal is clamped to the root,
// and links to foreign hosts are rejected.
func TestResolveURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		href    string
		want    string
		wantErr error
	}{
		{
			name: "relative path",
			href: "/de/deutschland/muenster/",
			want: "https://data.matricula-online.eu/de/deutschland/muenster/",
		},
		{
			name: "absolute same-host url",
			href: "https://data.matricula-online.eu/de/",
			want: "https://data.matricula-online.eu/de/",
		},
		{
			name: "traversal cannot escape the host",
			href: "../../../../etc/passwd",
			want: "https://data.matricula-online.eu/etc/passwd",
		},
		{
			name:    "foreign host is rejected",
			href:    "https://evil.example.com/x",
			wantErr: ErrForeignHost,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := resolveURL(tt.href)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("resolveURL(%q) error = %v, want %v", tt.href, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveURL(%q): %v", tt.href, err)
			}
			if got != tt.want {
				t.Fatalf("resolveURL(%q) = %q, want %q", tt.href, got, tt.want)
			}
		})
	}
}
