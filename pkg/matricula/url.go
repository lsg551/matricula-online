package matricula

import (
	"fmt"

	"github.com/lsg551/matricula-online/pkg/matricula/types"

	"net/url"
	"strings"
)

const HOST = "data.matricula-online.eu"

type URLLevel int

const (
	ParishLevel = iota
	ChurchRegisterLevel
)

// Example:
// https://data.matricula-online.eu/en/deutschland/eichstaett/batzhausen/1-01/?pg=1.
type URLParts struct {
	locale             string // e.g. "en"
	country            string // e.g. "deutschland"
	diocese            string // e.g. "eichstaett"
	parish             string // e.g. "batzhausen"
	churchRegister     string // e.g. "1-01", may be empty
	churchRegisterPage string // e.g. "1" (from `?pg=1`), may be empty
}

// URL is a utility to parse and validate Matricula URLs. Specifically, to
// deduce whether certain strings are semantically valid Matricula URLs, i.e.
// of certain types such as URLs pointing to church registers.
//
// WARNING: This does not validate whether the URL actually points to a valid
// resource. Instead, this method works lexically, so a lot of false positives
// are possible.
type URL struct {
	raw    string
	parsed url.URL
}

// String returns the original raw URL string.
func (u URL) String() string { return u.raw }

// NewURL parses and validates a Matricula [URL].
// It returns an error if the URL is invalid or not a Matricula URL.
func NewURL(value string) (URL, error) {
	parsed, err := url.Parse(value)
	var zero URL
	if err != nil {
		return zero, fmt.Errorf("failed to parse %v as Matricula URL : %w", value, err)
	}
	if parsed.Host != HOST {
		return zero, fmt.Errorf("invalid host %q, expected %q", parsed.Host, HOST)
	}
	return URL{
		raw:    value,
		parsed: *parsed,
	}, nil
}

// IsChurchRegister returns true if the URL is a valid church register URL.
//
// Example of a church register URL:
// https://data.matricula-online.eu/en/deutschland/eichstaett/batzhausen/1-01/?pg=1.
// Such URLs follow the pattern:
//
//	"https://data.matricula-online.eu/<lang>/<country>/<diocese>/<parish>/<register>/?pg=<page>"
//
// However, the URL parameter `pg` is optional and may be omitted.
func (u URL) IsChurchRegister() bool {
	path := strings.Trim(u.parsed.Path, "/")
	parts := strings.Split(path, "/")
	return len(parts) == 5
}

func (u URL) IsParish() bool {
	path := strings.Trim(u.parsed.Path, "/")
	parts := strings.Split(path, "/")
	return len(parts) == 4
}

func (u URL) Parts() URLParts {
	path := strings.Trim(u.parsed.Path, "/")
	parts := strings.Split(path, "/")
	var up URLParts
	if len(parts) > 0 {
		up.locale = parts[0]
	}
	if len(parts) > 1 {
		up.country = parts[1]
	}
	if len(parts) > 2 {
		up.diocese = parts[2]
	}
	if len(parts) > 3 {
		up.parish = parts[3]
	}
	if len(parts) > 4 {
		up.churchRegister = parts[4]
	}
	q := u.parsed.Query()
	up.churchRegisterPage = q.Get("pg")
	return up
}

func (u URL) PrettyName(level URLLevel) string {
	switch level {
	case ParishLevel:
		parts := u.Parts()
		return fmt.Sprintf("%s", parts.parish)
	case ChurchRegisterLevel:
		parts := u.Parts()
		return fmt.Sprintf("%s > %s", parts.parish, parts.churchRegister)
	default:
		return u.String()
	}
}

const (
	SEARCH_URL = "https://data.matricula-online.eu/en/suchen/"
)

func NewSearchURL(options ...types.SearchOptions) string {
	u, _ := url.Parse(SEARCH_URL)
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
