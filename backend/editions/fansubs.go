package editions

import (
	"errors"
	"regexp"
	"strings"

	"github.com/adelylria/animenow/backend/htmlnode"
	"golang.org/x/net/html"
)

var fansubsChapter = regexp.MustCompile(`^Capítol (\d{1,6}(?:[.,]\d{1,3})?)(?:\s*:|$)`)

func parseFansubs(requestedID string, doc *html.Node) ([]Edition, error) {
	version := findByAttribute(doc, "data-version-slug", strings.TrimPrefix(fansubsPath, "/"))
	if version == nil || !fileID.MatchString(htmlnode.Attribute(version, "data-version-id")) {
		return nil, errors.New("la ficha de Fansubs.cat no identifica la versión de Yohoho Scanlation")
	}
	content := findByAttribute(doc, "id", "version-content-"+htmlnode.Attribute(version, "data-version-id"))
	if content != nil {
		if editions := yohohoFiles(content, requestedID); len(editions) > 0 {
			return editions, nil
		}
	}
	return nil, errors.New("Yohoho Scanlation no publica ese archivo con un número de capítulo en esta ficha")
}

func findByAttribute(doc *html.Node, key, value string) *html.Node {
	for n := range doc.Descendants() {
		if htmlnode.Attribute(n, key) == value {
			return n
		}
	}
	return nil
}

func yohohoFiles(content *html.Node, requestedID string) []Edition {
	var result []Edition
	seen := map[string]bool{}
	for row := range content.Descendants() {
		id := htmlnode.Attribute(row, "data-file-id")
		if !fileID.MatchString(id) || seen[id] || (requestedID != "" && requestedID != id) {
			continue
		}
		m := fansubsChapter.FindStringSubmatch(htmlnode.Attribute(row, "data-title-short"))
		if m == nil {
			continue
		}
		seen[id] = true
		result = append(result, yohohoEdition(strings.ReplaceAll(m[1], ",", "."), id))
	}
	return result
}
