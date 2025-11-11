package util

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

// DirectText extracts and returns the text nodes that are direct children of
// the given selection, concatenated into a single string.
func DirectText(s *goquery.Selection) string {
	var texts []string
	for _, node := range s.Nodes {
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.TextNode {
				texts = append(texts, c.Data)
			}
		}
	}
	return strings.TrimSpace(strings.Join(texts, ""))
}
