package extract

import (
	"errors"
	"net/url"
)

// ErrForeignHost is returned when a scraped link points at a host other than
// the site the pages were served from.
var ErrForeignHost = errors.New("link points at a foreign host")

// baseURL is the scheme and host that relative links in the scraped pages are
// resolved against. It is fixed: extraction is a pure function over the HTML
// and must not depend on mutable global state (the Scraper's WithBaseURL only
// affects where requests are *sent*, not where extracted links point).
const baseURL = "https://data.matricula-online.eu"

// resolveURL resolves href against [baseURL]. Relative paths are clamped to
// the root (so ".." segments cannot escape), and links that would point at a
// foreign host are rejected. It returns the absolute URL as a string.
func resolveURL(href string) (string, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(href)
	if err != nil {
		return "", err
	}
	u := base.ResolveReference(ref)
	if u.Host != base.Host {
		return "", ErrForeignHost
	}
	return u.String(), nil
}
