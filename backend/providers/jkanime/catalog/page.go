package catalog

import (
	"iter"
	"strings"

	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"golang.org/x/net/html"
)

// The layout of a series page is read only here. Since December 2026 a banner
// names and sums up the series, and a table lists its facts. Before, a card
// had it all; it is still read in case the publisher goes back to it.

// title is the publisher's name for the series.
func (s SeriesPage) title() string {
	if title := site.ElementText(site.FirstElement(s.Doc, "h1", "anime-title")); title != "" {
		return title
	}
	return site.ElementText(site.FirstElement(s.card(), "h3", ""))
}

// aliases lists the other names shown next to the title.
func (s SeriesPage) aliases() []string {
	if banner := site.ElementText(site.FirstElement(s.Doc, "div", "anime-alt-title")); banner != "" {
		return []string{banner}
	}
	card := s.card()
	if card == nil {
		return nil
	}
	var names []string
	for child := range card.ChildNodes() {
		if name := site.ElementText(child); child.Data == "span" && name != "" {
			names = append(names, name)
		}
	}
	return names
}

// description is the publisher's synopsis on a single line.
func (s SeriesPage) description() string {
	paragraph := site.FirstElement(s.Doc, "p", "anime-synopsis")
	if paragraph == nil {
		paragraph = site.FirstElement(s.card(), "p", "scroll")
	}
	if paragraph == nil {
		return ""
	}
	var text strings.Builder
	for node := range paragraph.Descendants() {
		if node.Type == html.TextNode {
			text.WriteString(node.Data)
		} else if node.Data == "br" {
			text.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

func (s SeriesPage) card() *html.Node {
	return site.FirstElement(s.Doc, "div", "anime_info")
}

// fact is a labelled value of the page, such as "Episodios" and "12".
type fact struct {
	key, value string     // In lower case, the key as labelKey writes it.
	item       *html.Node // The element that holds the value and its links.
}

// facts reads the labelled values of the page in their order.
func (s SeriesPage) facts() iter.Seq[fact] {
	return func(yield func(fact) bool) {
		for node := range s.Doc.Descendants() {
			if found, ok := readFact(node); ok && !yield(found) {
				return
			}
		}
	}
}

func readFact(node *html.Node) (fact, bool) {
	switch {
	case node.Data == "dt":
		item := nextElement(node)
		if item == nil || item.Data != "dd" {
			return fact{}, false
		}
		return newFact(site.ElementText(node), site.ElementText(item), item), true
	case node.Data == "span" && htmlnode.HasClass(node, "anime-score-value"):
		return newFact("puntuacion", site.ElementText(node), node), true
	case node.Data == "li":
		label, value, ok := strings.Cut(site.ElementText(node), ":")
		return newFact(label, value, node), ok
	default:
		return fact{}, false
	}
}

func newFact(label, value string, item *html.Node) fact {
	return fact{key: labelKey(label), value: strings.ToLower(strings.TrimSpace(value)), item: item}
}

func nextElement(node *html.Node) *html.Node {
	for next := node.NextSibling; next != nil; next = next.NextSibling {
		if next.Type == html.ElementNode {
			return next
		}
	}
	return nil
}
