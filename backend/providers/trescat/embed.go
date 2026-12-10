package trescat

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/youtube"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// EmbedKind identifies an official 3Cat player published for an episode.
const EmbedKind = "3cat-embed"

const playerOrigin = "https://www.3cat.cat"

var embedPath = regexp.MustCompile(`^/video/embed/[a-z0-9]+(?:-[a-z0-9]+)*/[1-9][0-9]*/$`)

// ValidEmbed checks that the official player belongs to this 3Cat edition.
func ValidEmbed(e editions.Edition) bool {
	id := officialEditionID(e)
	path, official := strings.CutPrefix(e.Host.URL, playerOrigin)
	return id != "" && e.Host.Kind == EmbedKind && official &&
		embedPath.MatchString(path) && strings.HasSuffix(path, "/"+id+"/")
}

func officialEditionID(e editions.Edition) string {
	id, prefixed := strings.CutPrefix(e.ID, "3cat-")
	path, official := strings.CutPrefix(e.PageURL, playerOrigin)
	if e.Provider != "3cat" || e.Audio != "ca" || e.Language != "" || !prefixed || !official ||
		!publicEpisodePath.MatchString(path) || !strings.HasSuffix(path, "/video/"+id+"/") {
		return ""
	}
	return id
}

// sharedPagePrefix is the only template where 3Cat publishes the Insereix
// control. The newer /3cat/ pages declare "embed":false and have no share code,
// and the listing's embedable flag does not match that control either.
const sharedPagePrefix = playerOrigin + "/tv3/sx3/"

// OfficialPlayer replaces the selected external edition with the official
// player when its publisher allows embedding it.
func OfficialPlayer(ctx context.Context, client *providerhttp.Client, e editions.Edition) (editions.Edition, error) {
	if strings.HasPrefix(e.ID, youtube.SX3EditionPrefix) {
		return youtube.WithOfficialPlayer(ctx, client, e)
	}
	return withSharedPlayer(ctx, client, e)
}

// withSharedPlayer uses the iframe 3Cat publishes for the selected episode,
// when available. Any unavailable share code leaves the verified page intact.
func withSharedPlayer(ctx context.Context, client *providerhttp.Client, e editions.Edition) (editions.Edition, error) {
	if e.Host.Kind != "external" || e.Host.URL != e.PageURL || officialEditionID(e) == "" ||
		!strings.HasPrefix(e.PageURL, sharedPagePrefix) {
		return e, nil
	}
	pageCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	doc, err := client.GetHTML(pageCtx, e.PageURL, 5*time.Minute)
	if canceled := ctx.Err(); canceled != nil {
		return editions.Edition{}, canceled
	}
	if err != nil {
		return e, nil
	}
	candidate := e
	candidate.Host = editions.Host{Kind: EmbedKind, URL: publishedEmbed(doc)}
	if ValidEmbed(candidate) {
		return candidate, nil
	}
	return e, nil
}

// publishedEmbed reads the code in the broadcaster's visible Insereix control.
func publishedEmbed(doc *html.Node) string {
	var code string
	for node := range doc.Descendants() {
		if !isShareInput(node) {
			continue
		}
		value := strings.TrimSpace(htmlnode.Attribute(node, "value"))
		if code != "" || value == "" || len(value) > 1024 {
			return ""
		}
		code = value
	}
	if code == "" {
		return ""
	}
	container := &html.Node{Type: html.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := html.ParseFragment(strings.NewReader(code), container)
	if err != nil || len(nodes) != 1 || nodes[0].DataAtom != atom.Iframe || nodes[0].FirstChild != nil {
		return ""
	}
	return iframeSource(nodes[0])
}

func isShareInput(node *html.Node) bool {
	if node.DataAtom != atom.Input || htmlnode.Attribute(node, "id") != "codiEmbed" || !htmlnode.HasClass(node, "embed") {
		return false
	}
	wrapper := node.Parent
	return wrapper != nil && wrapper.DataAtom == atom.Div && htmlnode.HasClass(wrapper, "F-codiEmbed") &&
		wrapper.Parent != nil && wrapper.Parent.DataAtom == atom.Div && htmlnode.HasClass(wrapper.Parent, "F-insereixCodi")
}

func iframeSource(frame *html.Node) string {
	var source string
	for _, attribute := range frame.Attr {
		switch attribute.Key {
		case "srcdoc":
			return ""
		case "src":
			if source != "" || attribute.Val == "" {
				return ""
			}
			source = attribute.Val
		}
	}
	return source
}
