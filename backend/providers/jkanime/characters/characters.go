// Package characters reads the characters JKAnime lists for its series.
package characters

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	jkcatalog "github.com/adelylria/animenow/backend/providers/jkanime/catalog"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// The provider keeps the character pictures in one folder, named by number.
var picture = regexp.MustCompile(`^https://cdn\.jkdesa\.com/assets/images/animes/personajes/[0-9]{1,10}\.(?:jpg|jpeg|webp|png)$`)

// A long biography is cut at this many characters.
const maxDescription = 4000

type row struct {
	Name  string  `json:"nombre"`
	Role  string  `json:"rol"`
	Info  *string `json:"info"`
	Image string  `json:"imagen"`
}

var roles = map[string]string{"principal": "main", "secundario": "supporting"}

// Cast reads the characters of the publisher's series for a catalog entry.
// Without a publisher series the cast is empty and has no URL.
func Cast(ctx context.Context, client *providerhttp.Client, anime catalog.Anime) (catalog.Cast, error) {
	empty := catalog.Cast{Characters: []catalog.Character{}}
	return jkcatalog.WithForm(ctx, client, anime, empty, func(form jkcatalog.Form) (catalog.Cast, error) {
		var rows []row
		if err := client.JKCharacters(ctx, form.URL, form.ID, form.Token, &rows); err != nil {
			return empty, err
		}
		return catalog.Cast{Characters: characters(rows), URL: form.URL + "personajes"}, nil
	})
}

// characters keeps the valid rows, the main characters first. Each group keeps
// the publisher's order.
func characters(rows []row) []catalog.Character {
	cast := make([]catalog.Character, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		name := displayName(row.Name)
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		character := catalog.Character{Name: name, Role: roles[strings.ToLower(strings.TrimSpace(row.Role))]}
		if picture.MatchString(row.Image) {
			character.Image = row.Image
		}
		if row.Info != nil {
			character.Description = plainText(*row.Info)
		}
		cast = append(cast, character)
	}
	slices.SortStableFunc(cast, func(a, b catalog.Character) int {
		return supporting(a) - supporting(b)
	})
	return cast
}

func supporting(c catalog.Character) int {
	if c.Role == "main" {
		return 0
	}
	return 1
}

// displayName turns the publisher's "Family, Given" into "Given Family".
func displayName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	family, given, found := strings.Cut(name, ", ")
	if !found || family == "" || given == "" || strings.Contains(given, ",") {
		return name
	}
	return given + " " + family
}

// plainText reads a biography written in HTML as lines of text.
func plainText(markup string) string {
	nodes, err := html.ParseFragment(strings.NewReader(markup), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return ""
	}
	var text strings.Builder
	for _, node := range nodes {
		writeText(&text, node)
	}
	var lines []string
	for line := range strings.SplitSeq(text.String(), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	description := strings.Join(lines, "\n")
	if runes := []rune(description); len(runes) > maxDescription {
		description = strings.TrimSpace(string(runes[:maxDescription])) + "…"
	}
	return description
}

func writeText(text *strings.Builder, node *html.Node) {
	switch {
	case node.Type == html.TextNode:
		text.WriteString(node.Data)
	case node.DataAtom == atom.Script || node.DataAtom == atom.Style:
		return
	case node.DataAtom == atom.Br || node.DataAtom == atom.P:
		text.WriteByte('\n')
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		writeText(text, child)
	}
}
