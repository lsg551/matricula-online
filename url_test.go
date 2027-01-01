package matricula

import (
	"errors"
	"net/url"
	"testing"

	"github.com/lsg551/matricula-online/internal/replay"
)

var pos = []string{
	"https://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/KB+001/?pg=1",
	"https://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/KB+001/",
	"https://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/KB+001",
}

func TestIsChurchRegister(t *testing.T) {
	t.Parallel()

	for _, input := range pos {
		u, err := NewURL(input)
		if err != nil {
			t.Errorf("expected %v to be a valid Matricula URL, got error: %v", input, err)
			continue
		}
		r, err := u.Resource()
		if err != nil {
			t.Errorf("could not get resource for URL %v: %v", input, err)
			continue
		}
		if r != URLResourceRegister {
			t.Errorf("expected %v to be a parish register URL", input)
		}
	}
}

// TestNewURL tests the validation performed by [NewURL].
func TestNewURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{
			name: "valid https url",
			url:  "https://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/",
		},
		{
			name:    "http scheme is rejected",
			url:     "http://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/",
			wantErr: true,
		},
		{
			name:    "ftp scheme is rejected",
			url:     "ftp://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/",
			wantErr: true,
		},
		{
			name:    "no scheme is rejected",
			url:     "//data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/",
			wantErr: true,
		},
		{
			name:    "wrong host is rejected",
			url:     "https://example.com/en/deutschland/aachen/aachen-hl-kreuz/",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewURL(tt.url)
			if gotErr := err != nil; gotErr != tt.wantErr {
				t.Errorf("NewURL(%q) error = %v, wantErr %v", tt.url, err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, ErrInvalidURL) {
				t.Errorf("NewURL(%q) error = %v, want ErrInvalidURL", tt.url, err)
			}
		})
	}
}

// TestParts tests the [URL.Parts] method.
func TestParts(t *testing.T) {
	t.Parallel()

	u, err := NewURL("https://data.matricula-online.eu/en/deutschland/eichstaett/batzhausen/1-01/?pg=1")
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	parts, err := u.Parts()
	if err != nil {
		t.Fatalf("extract parts: %v", err)
	}

	if parts.Locale != "en" {
		t.Errorf("expected locale 'en', got %q", parts.Locale)
	}
	if parts.Country != "deutschland" {
		t.Errorf("expected country 'deutschland', got %q", parts.Country)
	}
	if parts.Diocese != "eichstaett" {
		t.Errorf("expected diocese 'eichstaett', got %q", parts.Diocese)
	}
	if parts.Parish != "batzhausen" {
		t.Errorf("expected parish 'batzhausen', got %q", parts.Parish)
	}
	if parts.Register != "1-01" {
		t.Errorf("expected church register '1-01', got %q", parts.Register)
	}
}

// TestParts_rejectsUnsafeSegments checks that URL segments which would be
// unsafe to use as path elements are rejected by [URL.Parts].
func TestParts_rejectsUnsafeSegments(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		url  string
	}{
		{
			name: "parent directory segment",
			url:  "https://data.matricula-online.eu/en/../../x/y/",
		},
		{
			name: "current directory segment",
			url:  "https://data.matricula-online.eu/en/./aachen/aachen-hl-kreuz/",
		},
		{
			name: "empty segment",
			url:  "https://data.matricula-online.eu/en//aachen/aachen-hl-kreuz/",
		},
		{
			name: "encoded backslash",
			url:  "https://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/KB%5C001/",
		},
		{
			name: "parent directory as register",
			url:  "https://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/../",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			u, err := NewURL(tt.url)
			if err != nil {
				t.Fatalf("NewURL(%q) error = %v, want valid URL", tt.url, err)
			}
			_, err = u.Parts()
			if !errors.Is(err, ErrInvalidURL) {
				t.Errorf("Parts(%q) error = %v, want ErrInvalidURL", tt.url, err)
			}
		})
	}
}

// TestSeaerchURL tests the [NewSearchURL] function and its options.
func TestSearchURL(t *testing.T) {
	t.Parallel()

	// NOTE: this test is obviously not tolerant against position changes of
	// URL parameters, and white-box-tests the function's implementation.

	tests := []struct {
		options  []SearchOption
		expected string
	}{
		{
			options:  []SearchOption{},
			expected: "https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_range=1500%2C2000",
		},
		{
			options:  []SearchOption{WithPlace("Aachen")},
			expected: "https://data.matricula-online.eu/en/suchen/?place=Aachen&diocese=&date_range=1500%2C2000",
		},
		{
			options:  []SearchOption{WithPlace("Aachen Test")},
			expected: "https://data.matricula-online.eu/en/suchen/?place=Aachen+Test&diocese=&date_range=1500%2C2000",
		},
		{
			options:  []SearchOption{WithDiocese(4)},
			expected: "https://data.matricula-online.eu/en/suchen/?place=&diocese=4&date_range=1500%2C2000",
		},
		{
			options:  []SearchOption{WithDateFilter(1800, 1900)},
			expected: "https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_filter=on&date_range=1800%2C1900",
		},
		{
			// an open upper bound falls back to the default end year
			options:  []SearchOption{WithDateFilter(1800, 0)},
			expected: "https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_filter=on&date_range=1800%2C2000",
		},
		{
			// an open lower bound falls back to the default start year
			options:  []SearchOption{WithDateFilter(0, 1871)},
			expected: "https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_filter=on&date_range=1500%2C1871",
		},
		{
			options: []SearchOption{
				WithPlace("Aachen"),
				WithDiocese(4),
				WithDateFilter(1800, 1900),
			},
			expected: "https://data.matricula-online.eu/en/suchen/?place=Aachen&diocese=4&date_filter=on&date_range=1800%2C1900",
		},
	}

	for _, test := range tests {
		result := NewSearchURL(test.options...)
		resultURL, err := url.Parse(result)
		if err != nil {
			t.Fatalf("parse generated url %q: %v", result, err)
		}
		resultParams := resultURL.Query()

		expectedURL, err := url.Parse(test.expected)
		if err != nil {
			t.Fatalf("parse expected url %q: %v", test.expected, err)
		}
		expectedParams := expectedURL.Query()

		if !eqParams(t, resultParams, expectedParams) {
			t.Errorf("for options %v, expected URL parameters %v, got %v", test.options, expectedParams, resultParams)
		}

	}
}

// TestUnexpectedResourceError checks that a function which expects a URL of
// one resource level returns an [UnexpectedResourceError] for a valid URL of
// the other level: the error matches [ErrUnexpectedResource] and carries both
// levels.
func TestUnexpectedResourceError(t *testing.T) {
	t.Parallel()

	const parishURL = "https://data.matricula-online.eu/en/oesterreich/wien/hoebersdorf/"
	tests := []struct {
		name     string
		expected URLResource // the level the function expects
		call     func(t *testing.T, url string) error
	}{
		{
			name:     "Parish",
			expected: URLResourceParish,
			call: func(t *testing.T, url string) error {
				_, err := testScraper(replay.New(t)).Parish(t.Context(), url)
				return err
			},
		},
		{
			name:     "ChurchRegisterSources",
			expected: URLResourceRegister,
			call: func(t *testing.T, url string) error {
				_, err := testScraper(replay.New(t)).ChurchRegisterSources(t.Context(), url)
				return err
			},
		},
		{
			name:     "NewParishPaginationURL",
			expected: URLResourceParish,
			call: func(t *testing.T, url string) error {
				_, err := NewParishPaginationURL(mustParseURL(t, url), 2)
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// a valid URL of the level the function does not expect
			wrong, got := parishURL, URLResourceParish
			if tt.expected == URLResourceParish {
				wrong, got = registerURL, URLResourceRegister
			}
			err := tt.call(t, wrong)
			if !errors.Is(err, ErrUnexpectedResource) {
				t.Fatalf("error for a %s URL = %v, want errors.Is %v", got, err, ErrUnexpectedResource)
			}
			var unexpected *UnexpectedResourceError
			if !errors.As(err, &unexpected) {
				t.Fatalf("error for a %s URL = %v, want a *UnexpectedResourceError", got, err)
			}
			if unexpected.Expected != tt.expected || unexpected.Got != got {
				t.Errorf("UnexpectedResourceError = expected %v, got %v; want expected %v, got %v",
					unexpected.Expected, unexpected.Got, tt.expected, got)
			}
			if want := "expected " + tt.expected.String() + ", got " + got.String(); unexpected.Error() != want {
				t.Errorf("UnexpectedResourceError.Error() = %q, want %q", unexpected.Error(), want)
			}
		})
	}
}

// TestNewParishPaginationURL tests the [NewParishPaginationURL] function.
func TestNewParishPaginationURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		parish  URL
		page    int
		want    string
		wantErr bool
	}{
		{
			name:    "valid parish URL and page number",
			parish:  mustParseURL(t, "https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/"),
			page:    1,
			want:    "https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/",
			wantErr: false,
		},
		{
			name:    "valid parish URL and page number",
			parish:  mustParseURL(t, "https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/"),
			page:    2,
			want:    "https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/?page=2",
			wantErr: false,
		},
		{
			name:    "negative page number",
			parish:  mustParseURL(t, "https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/"),
			page:    0,
			want:    "",
			wantErr: true,
		},
		{
			name:    "invalid parish url",
			parish:  mustParseURL(t, "https://data.matricula-online.eu/de/deutschland/muenster/"),
			page:    0,
			want:    "",
			wantErr: true,
		},
		{
			name:    "invalid parish url",
			parish:  mustParseURL(t, "https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/SA_AhaM/?pg=1"),
			page:    0,
			want:    "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, gotErr := NewParishPaginationURL(tt.parish, tt.page)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("NewParishPaginationURL() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("NewParishPaginationURL() succeeded unexpectedly")
			}
			if got != tt.want {
				t.Errorf("NewParishPaginationURL() = %v, want %v", got, tt.want)
			}
		})
	}
}
