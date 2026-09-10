package extract

// This file contains functions to extracts various pieces of information from
// a *specific church register page*,
// f.e. https://data.matricula-online.eu/en/slovenia/maribor/apace/00004/?pg=1

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var (
	sourceURLPattern = `dv1\s*=\s*new\s+arc\.imageview\.MatriculaDocView\(\"document\",\s*\{[^}]*\"labels\"\s*:\s*(\[[^\]]*\]),[^}]*\"files\"\s*:\s*(\[[^\]]*\])`
	sourceURLRegex   = regexp.MustCompile(sourceURLPattern)
)

type ImageSource struct {
	Label string `json:"label"` // name of the image as shown in the UI
	URL   string `json:"url"`   // URL pointing to the image file
}

// SourceURLs is a utility function that extracts the base64 encoded
// source URLs of church register images from the HTML page content.
//
// NOTE: When visiting a church register page, Matricula Online "hides" / embeds
// the actual image URLs inside a <script> tag as base64-encoded strings. This
// function extracts and decodes those URLs. They point to JPEG images of the
// church register pages.
//
// Pass the entire HTML document as a goquery Selection.
// Returns a slice of [source] structs, each containing a Label and the decoded
// URL.
func SourceURLs(s *goquery.Selection) ([]ImageSource, error) {
	scriptContent, err := LastScriptTag(s)
	if err != nil {
		return nil, fmt.Errorf("extracting last script tag: %w", err)
	}

	// NOTE: dv1 is some JavaScript variable inside the <script> tag that holds
	// the labels + URLs as base64-encoded strings
	dv1 := sourceURLRegex.FindStringSubmatch(scriptContent)
	if len(dv1) < 3 {
		return nil, fmt.Errorf("extract dv1 variable from script content in raw HTML")
	}
	labelsStr := dv1[1]
	filesStr := dv1[2]

	var (
		sources []ImageSource
		labels  []string
		urls    []string
	)

	if err := json.Unmarshal([]byte(labelsStr), &labels); err != nil {
		return nil, fmt.Errorf("unmarshalling labels: %w", err)
	}

	if err := json.Unmarshal([]byte(filesStr), &urls); err != nil {
		return nil, fmt.Errorf("unmarshalling urls: %w", err)
	}

	for i := range urls {
		// URLs are of the form "/image/<base64>/"; trim to get the base64 part
		raw := strings.TrimSpace(urls[i])
		raw = strings.TrimPrefix(raw, "/image/")
		raw = strings.Trim(raw, "/")

		if raw == "" {
			return nil, fmt.Errorf("empty base64 url segment after trimming: %q", urls[i])
		}

		decoded, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			return nil, fmt.Errorf("decoding base64 url: %w", err)
		}

		urls[i] = string(decoded)
	}

	if len(labels) != len(urls) {
		return nil, fmt.Errorf("mismatch in lengths: %d labels, %d urls", len(labels), len(urls))
	}

	for i := range labels {
		sources = append(sources, ImageSource{
			Label: labels[i],
			URL:   urls[i],
		})
	}

	return sources, nil
}
