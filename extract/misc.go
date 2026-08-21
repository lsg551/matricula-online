package extract

import (
	"fmt"

	"github.com/PuerkitoBio/goquery"
)

// LastScriptTag extracts and returns the content of the last <script> tag
// within the body of the provided goquery Selection.
//
// This is useful for extracting the important last script tag on two pages:
//   - parish page (contains coordinates of the parish)
//   - church register page (embeds the base64-encoded image URLs)
func LastScriptTag(s *goquery.Selection) (string, error) {
	scriptTag := s.Find("body script").Last()
	scriptContent := scriptTag.Text()

	if scriptContent == "" {
		return "", fmt.Errorf("find script tag in HTML body")
	}

	return scriptContent, nil
}

// DefinitionList parses a given definition list <dl> and returns it as a
// key-value map. If the <dl> does not contain any <dt> or <dd> elements
// (key and value), an empty map is returned. If the processing fails,
// an error is returned.
func DefinitionList(s *goquery.Selection) (map[string]string, error) {
	result := make(map[string]string)

	keys := s.Find("dt")
	values := s.Find("dd")

	if keys.Length() == 0 || values.Length() == 0 {
		// no keys or values found, return empty map without error
		return result, nil
	}

	if keys.Length() != values.Length() {
		return result, fmt.Errorf("mismatched number of <dt> and <dd> elements: %d keys, %d values", keys.Length(), values.Length())
	}

	keys.Each(func(i int, keySel *goquery.Selection) {
		valueSel := values.Eq(i)
		key := keySel.Text()
		value := valueSel.Text()
		result[key] = value
	})

	return result, nil
}
