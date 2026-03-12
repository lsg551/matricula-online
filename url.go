package matricula

import (
	"errors"
	"fmt"
	"strconv"

	"net/url"
	"strings"

	"github.com/lsg551/matricula-online/types"
)

const (
	host = "data.matricula-online.eu"
	// WARNING: This is url alone is not suitable for searching. It only leads
	// to the web page. Instead,
	// https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_range=1500%2C2000
	// is the url that leads to all search results.
	baseSearchUrl = "https://data.matricula-online.eu/en/suchen/"
)

var (
	// ErrInvalidURL is returned when a URL is not a valid Matricula Online URL.
	ErrInvalidURL = errors.New("invalid Matricula Online URL")
	// ErrUnknownResource is returned when the resource level of a URL cannot
	// be determined.
	ErrUnknownResource = errors.New("undetermined resource level")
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

// NewSearchUrl constructs a search URL for https://data.matricula-online.eu/en/suchen/
// with the given search options.
func NewSearchUrl(opts ...SearchOption) string {
	var options types.SearchOptions
	for _, opt := range opts {
		opt(&options)
	}

	u, _ := url.Parse(baseSearchUrl)
	q := u.Query()

	// NOTE: the minimal URL must be:
	// 	https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_range=1500%2C2000
	// i.e., with empty values, which will show all results. If no param is
	// set, actually no results are shown. Little exception: 'date_filter=on' is only set
	// if true, if false, the parameter is omitted.

	q.Set("place", options.Place)

	if options.Diocese != 0 {
		q.Set("diocese", fmt.Sprintf("%d", options.Diocese))
	} else {
		q.Set("diocese", "")
	}

	if options.DateFilter {
		q.Set("date_filter", "on")
		q.Set("date_range", fmt.Sprintf("%d,%d", options.DateRange[0], options.DateRange[1]))
	} else {
		q.Set("date_range", "1500,2000") // default range
	}

	u.RawQuery = q.Encode()
	return u.String()
}

// NewParishPaginationUrl takes the given parish [URL] and a positive page
// number, and constructs the URL for the given page of the church register
// listing.
//
// For example, [Status Animarum] has 5 pages of church registers in total.
// Each page has a distinct URL, beginning with page 2 appending a URL parameter
// `?page=2` to the parish URL.
//
// [Status Animarum]: https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum
func NewParishPaginationUrl(parish URL, page uint8) (string, error) {
	if page == 0 {
		return "", fmt.Errorf("page number must be greater than 0")
	}

	if r, err := parish.Resource(); err != nil {
		return "", fmt.Errorf("determine resource level: %w", err)
	} else if r != UrlResourceParish {
		return "", fmt.Errorf("expected parish URL, got %s URL", r)
	}

	if page == 1 {
		// page=1 does not append the query parameter, return as is
		return parish.String(), nil
	}

	// Strip any existing URL parameters, then append `?page=<n>` for page > 1.
	q := url.Values{}
	q.Set("page", strconv.Itoa(int(page)))
	parish.parsed.RawQuery = q.Encode()

	return parish.parsed.String(), nil
}
