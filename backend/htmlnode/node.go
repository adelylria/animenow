// Package htmlnode reads attributes, classes, and text from HTML nodes.
package htmlnode

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// Attribute returns the first value with the given key, or an empty string.
func Attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// HasClass reports whether class is a whole token in the class attribute.
func HasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(Attribute(n, "class")), class)
}

// TextContent joins descendant text nodes and trims the surrounding whitespace.
func TextContent(n *html.Node) string {
	var out strings.Builder
	for node := range n.Descendants() {
		if node.Type == html.TextNode {
			out.WriteString(node.Data)
		}
	}
	return strings.TrimSpace(out.String())
}
