package extract

// This file contains functions to extracts various pieces of information from
// a *parish page*, f.e. https://data.matricula-online.eu/en/slovenia/maribor/beltinci/

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"

	"github.com/lsg551/matricula-online/pkg/matricula/types"

	"github.com/PuerkitoBio/goquery"
)

// ==================== (1) coordinates of the parish  ====================

// Coordinates are hidden in the last <script> tag in the body within a
// JavaScript variable called `feature`. This regular expression extracts
// the coordinates from that variable.
var coordPattern = `POINT \((-?\d+\.\d+)\s+(-?\d+\.\d+)\)`
var coordRegex = regexp.MustCompile(coordPattern)

// Coordinates extracts the geographical coordinates (latitude and longitude)
// of a parish from the HTML page content of a parish page.
func Coordinates(s *goquery.Selection) (types.Coordinates, error) {
	var coords types.Coordinates

	scriptContent, err := LastScriptTag(s)
	if err != nil {
		return coords, fmt.Errorf("error extracting last script tag: %v", err)
	}

	matches := coordRegex.FindStringSubmatch(scriptContent)
	if len(matches) != 3 {
		return coords, fmt.Errorf("could not extract coordinates from script content in raw HTML")
	}

	if _, err = fmt.Sscanf(matches[0], "POINT (%f %f)", &coords.Longitude, &coords.Latitude); err != nil {
		return coords, fmt.Errorf("error parsing coordinates: %v", err)
	}

	return coords, nil
}

// ==================== (2) external link in the description ====================

// ExternalRef tries to extract an external reference URL from a parish page if
// no church registers are listed directly on the page.
//
// For example, this parish https://data.matricula-online.eu/en/deutschland/essen/BE-BOTC/
// has no church registers listed, but a reference to an external site with the
// actual data.
//
// ExternalRef uses a simple heuristic: check if there's a link <a> at the end
// of the description <div>, then return it's href. This is obviously not very
// robust against false positives and might miss an actual reference, if it's
// not formatted as expected.
func ExternalRef(page *goquery.Selection) (string, error) {
	desc := page.Find("div.description")

	// look for an <a> tag at the end of the description,
	// it might be nested in <p> tags though

	lastAnchor := desc.Find("a").Last()
	if lastAnchor.Length() == 0 {
		return "", fmt.Errorf("no external reference link found in parish description")
	}

	href, exists := lastAnchor.Attr("href")
	if !exists || href == "" {
		return "", fmt.Errorf("no href attribute found in external reference link")
	}

	return href, nil
}

// ==================== (3) registers table  ====================

// ErrNoChurchRegisters is returned by [ChurchRegisters] if no church registers
// table could be found on the page.s This indicates that the parish page
// does not list any registers directly, but might have an external reference
// instead (see [ExternalRef]).
var ErrNoChurchRegisters = errors.New("no church registers table found")

// ChurchRegisters extracts the church registers table from a parish page,
// parses the rows and returns a slice of [types.ChurchRegister] structs.
// If the page does not contain a church registers table, it returns
// [ErrNoChurchRegisters]. Try to extract an external reference instead
// via [ExternalRef] in that case. If any other error occurs, it is returned
// as well, but the function tries to parse as many rows as possible.
func ChurchRegisters(page *goquery.Selection) ([]types.ChurchRegister, []error) {
	var registers []types.ChurchRegister
	var errs []error

	table := page.Find(".table-responsive table")
	rows := table.Find("tr")

	// the table might be empty, then it's assumed to be a page
	// with an external reference only
	if table.Length() == 0 || rows.Length() == 0 {
		return registers, []error{ErrNoChurchRegisters}
	}

	// each register has 2 rows, exclude header row
	numRegisters := (rows.Length() - 1) / 2
	registers = make([]types.ChurchRegister, numRegisters)

	rows.Each(func(i int, row *goquery.Selection) {
		if i == 0 {
			return // skip first <tr>, bc it's the header row
		} else {
			i -= 1 // adjust index to exclude header row
		}

		// index for assigning register row / notes row to the same register
		var idx = (i - (i % 2)) / 2

		if i%2 == 0 { // even = register
			// TODO: validate fields

			path := row.Find("td").First().Find("a").AttrOr("href", "")
			if path == "" {
				errs = append(errs, fmt.Errorf("missing URL for register in row %d", i))
			} else {
				u, err := url.JoinPath("https://data.matricula-online.eu", path)
				if err != nil {
					errs = append(errs, fmt.Errorf("joining URL for register in row %d: %v", i, err))
				} else {
					path = u
				}
			}

			registers[idx] = types.ChurchRegister{
				URL:        path,
				ArchivalID: row.Find("td").Eq(1).Text(),
				Type:       row.Find("td").Eq(2).Text(),
				Date:       row.Find("td").Eq(3).Text(),
			}
		} else { // odd = notes for the register in the previous row
			dl := row.Find("td dl")
			if dl.Length() == 0 {
				slog.Warn("No <dl> has been found, this might indicate wrong parsing.")
				return // no notes found
			}

			list, err := DefinitionList(dl)
			if err != nil {
				errs = append(errs, fmt.Errorf("parsing notes for register %d: %v", idx, err))
				return
			}

			b := new(bytes.Buffer)
			for key, value := range list {
				fmt.Fprintf(b, "%s=\"%s\"\n", key, value)
			}

			registers[idx].Notes = b.String()
		}

	})

	return registers, errs
}

// ==================== (4) parish description  ====================

// ParishDescription extracts the description text from a parish page.
// The description is either empty, or contains a lot of information,
// usually formatted with HTML.
//
// The function does NOT error if the description has no content.
func ParishDescription(page *goquery.Selection) (string, error) {
	desc := page.Find("div.description")

	return desc.Text(), nil
}

// ==================== (5) other parish metadata  ====================

// ParishMetadata extracts all relevant metadata from a parish page, including
// the data from [ParishDescription] and [Coordinates].
//
// Notes:
//   - This function does NOT set URL for [types.ParishMetadata], as it does
//     not have access to the HTTP request.
//   - It also does NOT set IsReferenceOnly for [types.ParishMetadata], as this
//     must be checked externally through [ChurchRegisters]. [ExternalRef] will
//     then try to extract the external reference URL if needed.
func ParishMetadata(page *goquery.Selection) (types.ParishMetadata, error) {
	var meta types.ParishMetadata

	breadcrumbs := page.Find("#page-main-content .breadcrumb li")
	// breadcrumb indices:
	// 0 = "Fonds" (skip)
	// 1 = <country>
	country := breadcrumbs.Eq(1).Find("a").Text()
	// 2 = <diocese>
	diocese := breadcrumbs.Eq(2).Find("a").Text()
	// 3 = <parish> (the active item)
	parish := breadcrumbs.Eq(3).Text()

	if country == "" {
		return meta, fmt.Errorf("extracting country from breadcrumbs: %v", country)
	}
	if diocese == "" {
		return meta, fmt.Errorf("extracting diocese from breadcrumbs: %v", diocese)
	}
	if parish == "" {
		return meta, fmt.Errorf("extracting parish from breadcrumbs: %v", parish)
	}

	meta.Country = country
	meta.Diocese = diocese
	meta.Name = parish

	desc, err := ParishDescription(page)
	if err != nil {
		return meta, fmt.Errorf("extracting parish description: %v", err)
	}
	meta.Description = desc

	coord, err := Coordinates(page)
	if err != nil {
		return meta, fmt.Errorf("extracting parish coordinates: %v", err)
	}
	meta.Coordinates = coord

	return meta, nil
}
