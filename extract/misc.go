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

// DefinitionList parses a given definition list <dl> and returns its <dt>/<dd>
// pairs as [key, value] tuples in document order. If the <dl> does not contain
// any <dt> or <dd> elements, an empty slice is returned. If the processing
// fails, an error is returned.
func DefinitionList(s *goquery.Selection) ([][2]string, error) {
	keys := s.Find("dt")
	values := s.Find("dd")

	if keys.Length() == 0 || values.Length() == 0 {
		// no keys or values found, return empty slice without error
		return nil, nil
	}

	if keys.Length() != values.Length() {
		return nil, fmt.Errorf("mismatched number of <dt> and <dd> elements: %d keys, %d values", keys.Length(), values.Length())
	}

	result := make([][2]string, 0, keys.Length())
	keys.Each(func(i int, keySel *goquery.Selection) {
		valueSel := values.Eq(i)
		result = append(result, [2]string{keySel.Text(), valueSel.Text()})
	})

	return result, nil
}
