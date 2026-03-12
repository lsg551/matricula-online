package util

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// TestDirectTest tests the [DirectText] function.
func TestDirectText(t *testing.T) {
	t.Parallel()

	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`
		<h4>
			12640 hits 
			<a href="#"><span></span> 12623 hits on map</a>
		</h4>
	`))

	h4 := doc.Find("h4")

	if DirectText(h4) != "12640 hits" {
		t.Errorf("expected '12640 hits', got '%s'", DirectText(h4))
	}
}
