package extract

// This file contains functions to extracts various pieces of information from
// a *parish page*, f.e. https://data.matricula-online.eu/en/slovenia/maribor/beltinci/

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/lsg551/matricula-online/types"

	"github.com/PuerkitoBio/goquery"
)

var (
	// ErrNoChurchRegisters indicates that the parish website does NOT contain
	// any church registers. This is indicated by the absence of a HTML table
	// on that page that would usually list all available church registers.
	//
	// The parish may be a reference-only page (see [types.ParishMetadata]'s
	// IsReferenceOnly field) that could ee extracted via [ExternalRef].
	ErrNoChurchRegisters = errors.New("no church registers table found")
	// ErrNoCoordinates indicates that no geographical coordinates could be
	// found for the parish. Note that some parishes are "virtual", e.g.,
	// an archive that does not have a physical location.
	ErrNoCoordinates = errors.New("no coordinates included")
)

// ==================== (1) coordinates of the parish  ====================

// Coordinates are hidden in the last <script> tag in the body within a
// JavaScript variable called `feature`. This regular expression extracts
// the coordinates from that variable.
var coordPattern = `POINT \((-?\d+\.\d+)\s+(-?\d+\.\d+)\)`
var coordRegex = regexp.MustCompile(coordPattern)

// Coordinates tries to extract the geographical coordinates of a parish from
// the HTML page content of a parish page. If the parish does not have
// [ErrNoCoordinates] is returned. Other errors may be returned when, for
// example, parsing failed.
func Coordinates(s *goquery.Selection) (types.Coordinates, error) {
	var coords types.Coordinates

	scriptContent, err := LastScriptTag(s)
	if err != nil {
		return coords, fmt.Errorf("extract last script tag: %v", err)
	}

	matches := coordRegex.FindStringSubmatch(scriptContent)
	if len(matches) != 3 {
		return coords, ErrNoCoordinates
	}

	if _, err = fmt.Sscanf(matches[0], "POINT (%f %f)", &coords.Longitude, &coords.Latitude); err != nil {
		return coords, fmt.Errorf("cast coordinates to float: %v", err)
	}

	return coords, nil
}

// ==================== (2) external link in the description ====================

// BUG: wont work for e.g. https://data.matricula-online.eu/de/italien/IT-RC/IT-B_S-Caterina/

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
		return "", fmt.Errorf("no external reference link in parish description")
	}

	href, exists := lastAnchor.Attr("href")
	if !exists || href == "" {
		return "", fmt.Errorf("no href attribute in external reference link")
	}

	return href, nil
}

// ==================== (3) registers table  ====================

// ChurchRegisters extracts the church registers table from a parish page,
// parses the rows and returns a slice of [types.ChurchRegister] structs.
//
// Note that if a parish's table of church registers is paginated, this method
// can not extract the other pages, as they are a different HTML page, paginated
// via the `?page=` query parameter.
//
// The function fails fast if any error occurs during processing.
//
// Notes:
//   - If the page does not contain a table with church registers, it returns
//     [ErrNoChurchRegisters]. Try to extract an external reference instead via
//     [ExternalRef] in this case.
//   - A [types.ChurchRegister] might be a placeholder and does not necessarily
//     point to an actual church register. See [types.ChurchRegister] for
//     details.
func ChurchRegisters(page *goquery.Selection) ([]types.ChurchRegister, error) {
	table := page.Find(".table-responsive table")
	rowSelection := table.Find("tr")
	// the table might be empty, then it's assumed to be a page
	// with an external reference only
	if table.Length() == 0 || rowSelection.Length() == 0 {
		return nil, ErrNoChurchRegisters
	}
	// just move the results into a slice, easier to do error handling in a
	// Go-native loop
	var rows []goquery.Selection
	rowSelection.Each(func(i int, row *goquery.Selection) {
		rows = append(rows, *row)
	})

	// each register has 2 rows, exclude header row
	numRegisters := (len(rows) - 1) / 2
	registers := make([]types.ChurchRegister, numRegisters)

	for i, row := range rows {
		if i == 0 {
			continue // skip first <tr>, bc it's the header row
		} else {
			i -= 1 // adjust index to exclude header row
		}

		// index for assigning register row / notes row to the same register
		var idx = (i - (i % 2)) / 2

		if i%2 == 0 { // even = register
			// TODO: validate fields

			// NOTE: when the church register is a placerholder, the first
			// button, normally containing the link to the webviewer, is a
			// <button> instead of an <a> tag and does not contain this href
			// attribute; `row` is a <tr> here

			isPlaceholder := row.Children().First().Find("button").Length() > 0
			var link string

			if !isPlaceholder {
				href := strings.TrimSpace(row.Find("td").First().Find("a").AttrOr("href", ""))
				if href == "" {
					return nil, fmt.Errorf("missing url in row %d", i)
				} else {
					u, err := url.JoinPath("https://data.matricula-online.eu", href)
					if err != nil {
						return nil, fmt.Errorf("join url in row %d: %v", i, err)
					} else {
						link = u
					}
				}
			}

			registers[idx] = types.ChurchRegister{
				IsPlaceholder: isPlaceholder,
				URL:           link,
				ArchivalID:    row.Find("td").Eq(1).Text(),
				Type:          row.Find("td").Eq(2).Text(),
				Date:          row.Find("td").Eq(3).Text(),
			}
		} else { // odd = notes for the register in the previous row
			dl := row.Find("td dl")
			if dl.Length() == 0 {
				return nil, fmt.Errorf("no <dl> found for notes of row %d", i)
			}

			list, err := DefinitionList(dl)
			if err != nil {
				return nil, fmt.Errorf("parse notes of row %d: %v", idx, err)

			}

			b := new(bytes.Buffer)
			for key, value := range list {
				fmt.Fprintf(b, "%s=\"%s\"\n", key, value)
			}

			registers[idx].Notes = b.String()
		}

	}

	return registers, nil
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

// TODO: maybe take the url as an argument and populate it?

// ParishMetadata extracts all relevant metadata from a parish page, including
// the data from [ParishDescription].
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
		return meta, fmt.Errorf("extract country from breadcrumbs: %v", country)
	}
	if diocese == "" {
		return meta, fmt.Errorf("extract diocese from breadcrumbs: %v", diocese)
	}
	if parish == "" {
		return meta, fmt.Errorf("extract parish from breadcrumbs: %v", parish)
	}

	meta.Country = country
	meta.Diocese = diocese
	meta.Name = parish

	desc, err := ParishDescription(page)
	if err != nil {
		return meta, fmt.Errorf("extract parish description: %v", err)
	}
	meta.Description = desc

	return meta, nil
}

// ==================== (6) table pagination  ====================

// ChurchRegisterPagination tries to extract a pagination from the church
// registers table of a parish page.
//
// Some parishes have a large quantity of church registers, for example
// [Status Animarum], causing the table to be paginated.
//
// If it finds a pagination, the number of the last page and ok will be
// returned. Otherwise nil values are returned. An error is returned if
// the parsing fails.
//
// [Status Animarum]: https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/
func ChurchRegisterPagination(page *goquery.Selection) (end int, ok bool, err error) {

	// pagination lives in a <ul class="pagination">
	list := page.Find("ul.pagination")
	if list.Length() == 0 {
		return 0, false, nil
	}

	// The pagination items are <li class="page-item">,
	// with the following classes:
	// 	.active = current page
	// 	.disabled = ellipsis for truncation
	// 	.d-done = chevron for next page
	items := list.Find("li.page-item")
	if items.Length() == 0 {
		return 0, false, fmt.Errorf("pagination list has no items")
	}

	// the actual numbers are inside <a class="page-link"> items
	// (the current pahe is in <span class="page-link"> though)
	var maxPageNum int

	for _, item := range items.EachIter() {
		if item.HasClass("disabled") {
			continue
		}

		pageNumStr := strings.TrimSpace(item.Find(".page-link").First().Text())
		if pageNumStr == "" {
			continue
		}

		pageNum, err := strconv.Atoi(pageNumStr)
		if err != nil {
			// controls like chevrons are not numeric page labels, skip
			continue
		}

		// find the maximum page number, which is the last page, and return that one
		if pageNum > maxPageNum {
			maxPageNum = pageNum
		}
	}

	return maxPageNum, true, nil
}

// ==================== (7) convenience function  ====================

// Parish extracts a single [types.Parish] from the HTML of one or more
// [goquery.Document]s of the same parish. This is usually only one document,
// but if the parish has paginated church registers, all these will be merged
// into one [types.Parish] struct.
//
// The first document in the slice is used to extract the parish metadata and
// coordinates, while the church registers are extracted from all documents and
// merged.
//
// The parish's url is only required to populate [types.ParishMetadata.URL].
//
// An error may be returned if any extraction step fails or no HTML document is
// provided.
//
// Parish is a convenience function that combines [ParishMetadata], [Coordinates],
// [ChurchRegisters] and [ExternalRef] in one step while handling the case of
// paginated church registers.
func Parish(url string, html ...*goquery.Document) (*types.Parish, error) {
	if len(html) == 0 {
		return nil, fmt.Errorf("no HTML document provided")
	}

	firstPage := html[0]

	meta, err := ParishMetadata(firstPage.Selection)
	if err != nil {
		return nil, fmt.Errorf("extract metadata: %w", err)
	}

	result := types.Parish{
		Metadata: meta,
	}
	result.Metadata.URL = url

	coord, err := Coordinates(firstPage.Selection)
	if err != nil && !errors.Is(err, ErrNoCoordinates) {
		return nil, fmt.Errorf("extract coordinates: %w", err)
	}
	result.Coordinates = coord

	for i, page := range html {
		registers, err := ChurchRegisters(page.Selection)
		if err != nil {
			if errors.Is(err, ErrNoChurchRegisters) {
				ref, err := ExternalRef(page.Selection)
				if err != nil {
					return nil, fmt.Errorf("extract external reference (page=%d): %w", i, err)
				}
				result.Metadata.IsReferenceOnly = true
				result.ExternalReference = ref
			} else {
				return nil, fmt.Errorf("extract church registers: %w", err)
			}
		}
		result.ChurchRegisters = append(result.ChurchRegisters, registers...)
	}

	return &result, nil
}
