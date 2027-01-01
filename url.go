package matricula

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	host = "data.matricula-online.eu"
	// DefaultBaseURL is the default scheme and host that the [Scraper] sends
	// its requests to. Use [WithBaseURL] to override it.
	DefaultBaseURL = "https://" + host
	// DefaultSearchURL is the base URL of the search page. Note that this URL
	// alone is not suitable for searching: it only leads to the empty search form.
	// Instead,
	// https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_range=1500%2C2000
	// is the URL that leads to *all* search results.
	DefaultSearchURL = DefaultBaseURL + "/en/suchen/"
	// defaultDateRangeStart and defaultDateRangeEnd are the bounds Matricula
	// Online shows when the date filter is enabled without a chosen year. A zero
	// bound in [WithDateFilter] falls back to them.
	defaultDateRangeStart = 1500
	defaultDateRangeEnd   = 2000
)

var (
	// ErrInvalidURL is returned when a URL is not a valid Matricula Online URL.
	ErrInvalidURL = errors.New("invalid Matricula Online URL")
	// ErrUnknownResource is returned when the resource level of a URL cannot
	// be determined.
	ErrUnknownResource = errors.New("undetermined resource level")
	// ErrUnexpectedResource is returned when a URL is valid but does not point
	// to the kind of resource a function expects, for example a parish URL
	// where a church register is needed.
	ErrUnexpectedResource = errors.New("unexpected resource level")
)

// URLResource denotes the level of the resource hierarchy in a Matricula [URL].
//
// A church register belongs to a parish, so [URLResourceParish] is the parent
// level and [URLResourceRegister] is the child level: register URLs are below
// parish URLs.
type URLResource int

const (
	// URLResourceParish is the resource level of URLs pointing to a parish's
	// homepage, listing all available church registers.
	URLResourceParish URLResource = iota
	// URLResourceRegister is the resource level of URLs pointing to a specific
	// church register, optionally with a page number.
	URLResourceRegister
)

func (r URLResource) String() string {
	switch r {
	case URLResourceParish:
		return "parish"
	case URLResourceRegister:
		return "church register"
	default:
		return "unknown"
	}
}

// UnexpectedResourceError is returned when a URL is valid but does not point
// to the kind of resource the function expected. It matches
// [ErrUnexpectedResource] via [errors.Is].
type UnexpectedResourceError struct {
	Expected URLResource
	Got      URLResource
}

func (e *UnexpectedResourceError) Error() string {
	return fmt.Sprintf("expected %s, got %s", e.Expected, e.Got)
}

// Is lets [errors.Is] treat this as [ErrUnexpectedResource].
func (e *UnexpectedResourceError) Is(target error) bool { return target == ErrUnexpectedResource }

// URLParts are the components of a Matricula [URL].
// Not all [URL]s will have all parts set, depending on the [URLResource] level.
type URLParts struct {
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
// The URL must use the https scheme and point to the Matricula Online host.
// Note that this only validates superficially up to the host name; it does not
// check whether the URL actually points to a valid resource. To further
// validate the URL for specific use cases, use the [URLResource] and
// [URLParts] methods.
func NewURL(u string) (URL, error) {
	var zero URL

	parsed, err := url.Parse(u)
	if err != nil {
		return zero, ErrInvalidURL
	}
	if parsed.Scheme != "https" || parsed.Host != host {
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
func (u URL) Resource() (URLResource, error) {
	path := strings.Trim(u.parsed.Path, "/")
	segments := strings.Split(path, "/")
	numSegments := len(segments)

	switch numSegments {
	case 4:
		return URLResourceParish, nil
	case 5:
		return URLResourceRegister, nil
	default:
		return -1, ErrUnknownResource
	}
}

// Parts extracts the components of the url. Not all parts will be set,
// depending on the [URLResource] level.
func (u URL) Parts() (URLParts, error) {
	path := strings.Trim(u.parsed.Path, "/")
	segments := strings.Split(path, "/")
	numSegments := len(segments)

	p := URLParts{}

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

	for _, seg := range segments[1:min(numSegments, 5)] {
		if !filepath.IsLocal(seg) || seg == "." || strings.ContainsAny(seg, `/\`) {
			return URLParts{}, ErrInvalidURL
		}
	}

	return p, nil
}

// NewSearchURL constructs a search URL for https://data.matricula-online.eu/en/suchen/
// with the given search options.
func NewSearchURL(opts ...SearchOption) string {
	var options searchOptions
	for _, opt := range opts {
		opt(&options)
	}

	u, _ := url.Parse(DefaultSearchURL)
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
		start, end := options.DateRange[0], options.DateRange[1]
		// Matricula rejects an open upper bound (date_range=1800,0 yields no
		// results), so a zero bound falls back to the default range.
		if start == 0 {
			start = defaultDateRangeStart
		}
		if end == 0 {
			end = defaultDateRangeEnd
		}
		q.Set("date_range", fmt.Sprintf("%d,%d", start, end))
	} else {
		q.Set("date_range", fmt.Sprintf("%d,%d", defaultDateRangeStart, defaultDateRangeEnd))
	}

	u.RawQuery = q.Encode()
	return u.String()
}

// NewParishPaginationURL takes the given parish [URL] and a positive page
// number, and constructs the URL for the given page of the church register
// listing.
//
// For example, [Status Animarum] has 5 pages of church registers in total.
// Each page has a distinct URL, beginning with page 2 appending a URL parameter
// `?page=2` to the parish URL.
//
// If parish is a valid URL of another resource level, an error matching
// [ErrUnexpectedResource] is returned.
//
// [Status Animarum]: https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum
func NewParishPaginationURL(parish URL, page int) (string, error) {
	if page == 0 {
		return "", fmt.Errorf("page number must be greater than 0")
	}

	if r, err := parish.Resource(); err != nil {
		return "", fmt.Errorf("determine resource level: %w", err)
	} else if r != URLResourceParish {
		return "", &UnexpectedResourceError{Expected: URLResourceParish, Got: r}
	}

	if page == 1 {
		// page=1 does not append the query parameter, return as is
		return parish.String(), nil
	}

	// Strip any existing URL parameters, then append `?page=<n>` for page > 1.
	q := url.Values{}
	q.Set("page", strconv.Itoa(page))
	parish.parsed.RawQuery = q.Encode()

	return parish.parsed.String(), nil
}
