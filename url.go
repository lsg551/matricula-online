package matricula

import (
	"fmt"

	"net/url"
	"strings"

	"github.com/lsg551/matricula-online/types"
)

const (
	host      = "data.matricula-online.eu"
	searchUrl = "https://data.matricula-online.eu/en/suchen/"
)

var (
	// ErrInvalidURL is returned when a URL is not a valid Matricula Online URL.
	ErrInvalidURL = fmt.Errorf("invalid Matricula Online URL")
	// ErrUnknownResource is returned when the resource level of a URL cannot
	// be determined.
	ErrUnknownResource = fmt.Errorf("undetermined resource level")
)

// UrlResource denotes the level of the resource hierarchy in a Matricula [URL].
//
// The hierarchy is as follows: [UrlResourceRegister] > [UrlResourceParish],
// meaning URLs with the [ResearchParish] level are below those with the
// [UrlResourceRegister] level.
type UrlResource int

const (
	// UrlResourceParish is the resource level of URLs pointing to a parish's
	// homepage, listing all available church registers.
	UrlResourceParish UrlResource = iota
	// UrlResourceRegister is the resource level of URLs pointing to a specific
	// church register, optionally with a page number.
	UrlResourceRegister
)

func (r UrlResource) String() string {
	switch r {
	case UrlResourceParish:
		return "parish"
	case UrlResourceRegister:
		return "church register"
	default:
		return "unknown"
	}
}

// UrlParts are the components of a Matricula [URL].
// Not all [URL]s will have all parts set, depending on the [UrlResource] level.
type UrlParts struct {
	Locale   string // ISO 639-1 language code, e.g. "en"
	Country  string // e.g. "deutschland"
	Diocese  string // Diocese or broader region, e.g. "eichstaett"
	Parish   string // Parish or archive, e.g. "batzhausen"
	Register string // Church register ID, e.g. "1-01"
}

// URL parses and validates Matricula URLs. It allows to extract structured
// information from each URL string.
//
// Note that this does not validate whether the URL actually points to a valid
// resource. Instead, this method works lexically, false positives are possible.
type URL struct {
	raw    string
	parsed url.URL
}

// NewURL parses and validates a Matricula [URL]. If the URL is not valid,
// [ErrInvalidURL] is returned.
//
// Note that the URL is only validated superficially up to the host name.
// To further validate the URL for specific use cases, use the [UrlResource]
// and [UrlParts] methods.
func NewURL(u string) (URL, error) {
	var zero URL

	parsed, err := url.Parse(u)
	if err != nil {
		return zero, ErrInvalidURL
	}
	if parsed.Host != host {
		return zero, ErrInvalidURL
	}

	return URL{
		raw:    u,
		parsed: *parsed,
	}, nil
}

// String returns the original URL string.
func (u URL) String() string { return u.raw }

// Resource determines the resource level of the url.
func (u URL) Resource() (UrlResource, error) {
	path := strings.Trim(u.parsed.Path, "/")
	segments := strings.Split(path, "/")
	numSegments := len(segments)

	switch numSegments {
	case 4:
		return UrlResourceParish, nil
	case 5:
		return UrlResourceRegister, nil
	default:
		return -1, ErrUnknownResource
	}
}

// Parts extracts the components of the url. Not all parts will be set,
// depending on the [UrlResource] level.
func (u URL) Parts() (UrlParts, error) {
	path := strings.Trim(u.parsed.Path, "/")
	segments := strings.Split(path, "/")
	numSegments := len(segments)

	p := UrlParts{}

	if numSegments > 0 {
		p.Locale = segments[0]
		if len(p.Locale) != 2 {
			return p, ErrInvalidURL
		}
	}
	if numSegments > 1 {
		p.Country = segments[1]
	}
	if numSegments > 2 {
		p.Diocese = segments[2]
	}
	if numSegments > 3 {
		p.Parish = segments[3]
	}
	if numSegments > 4 {
		p.Register = segments[4]
	}

	return p, nil
}

// PrettyName returns a human-readable name for the url.
func (u URL) PrettyName() string {
	level, err := u.Resource()
	if err != nil {
		return u.String()
	}
	parts, err := u.Parts()
	if err != nil {
		return u.String()
	}

	switch level {
	case UrlResourceParish:
		return fmt.Sprintf("%s", parts.Parish)

	case UrlResourceRegister:
		return fmt.Sprintf("%s > %s", parts.Parish, parts.Register)

	default:
		return u.String()
	}
}

// NewSearchUrl constructs a search URL (https://data.matricula-online.eu/en/suchen/)
// with the given search options.
func NewSearchUrl(options ...types.SearchOptions) string {
	u, _ := url.Parse(searchUrl)
	q := u.Query()
	for _, opt := range options {
		if opt.Place != "" {
			q.Set("place", opt.Place)
		}
		if opt.Diocese != 0 {
			q.Set("diocese", fmt.Sprintf("%d", opt.Diocese))
		}
		if opt.DateFilter {
			q.Set("date_filter", "on")
			q.Set("date_range", fmt.Sprintf("%d,%d", opt.DateRange[0], opt.DateRange[1]))
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}
