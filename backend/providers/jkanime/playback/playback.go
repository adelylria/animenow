// Package playback reads published episodes and verifies JKAnime players.
package playback

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
	jkcatalog "github.com/adelylria/animenow/backend/providers/jkanime/catalog"
	"golang.org/x/net/html"
)

func Lookup(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, episode string) ([]editions.Edition, error) {
	items, err := Advertised(ctx, client, anime, episode)
	if err != nil {
		return nil, err
	}
	return availableFiles(ctx, client, items)
}

// Resolve checks just the chosen player or MEGA copy.
func Resolve(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, episode, id string) (editions.Edition, error) {
	items, err := Advertised(ctx, client, anime, episode)
	if err != nil {
		return editions.Edition{}, err
	}
	for _, item := range items {
		if item.ID == id {
			checked, err := availableFiles(ctx, client, []editions.Edition{item})
			if err != nil {
				return editions.Edition{}, err
			}
			if len(checked) == 1 {
				return checked[0], nil
			}
			break
		}
	}
	return editions.Edition{}, catalog.ErrNotFound
}

// Advertised reads the selected chapter's actual language and server options.
func Advertised(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, episode string) ([]editions.Edition, error) {
	if !editions.ValidEpisode(episode) {
		return nil, nil
	}
	if !jkcatalog.AllowsEpisode(anime, episode) {
		return nil, nil
	}
	series, err := jkcatalog.Open(ctx, client, anime)
	if err != nil || series.Doc == nil {
		return nil, err
	}
	return episodeEditions(ctx, client, series, episode)
}

func episodeEditions(ctx context.Context, client *providerhttp.Client, series jkcatalog.SeriesPage, number string) ([]editions.Edition, error) {
	if series.Episodes.First > 0 && !series.Episodes.Allows(number) {
		return nil, nil
	}
	page, err := client.GetHTML(ctx, series.URL+number+"/", 5*time.Minute)
	if errors.Is(err, providerhttp.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return editions.JKEpisodeEditions(page, series.ExpectedTitle, series.Slug, number)
}

func availableFiles(ctx context.Context, client *providerhttp.Client, entries []editions.Edition) ([]editions.Edition, error) {
	var matches []editions.Edition
	var lastErr error
	// Legacy all-source callers inspect a bounded sample. A direct selection
	// always passes exactly one item, regardless of its position in the list.
	for _, item := range entries[:min(len(entries), 6)] {
		available, err := verifyCopy(ctx, client, item.Host)
		if errors.Is(err, providerhttp.ErrNotFound) {
			continue
		}
		if err != nil {
			lastErr = err
			if ctx.Err() != nil || errors.Is(err, providerhttp.ErrRateLimited) {
				break
			}
			continue
		}
		if available {
			matches = append(matches, item)
		}
	}
	if len(matches) == 0 {
		return nil, lastErr
	}
	return matches, nil
}

func verifyCopy(ctx context.Context, client *providerhttp.Client, host editions.Host) (bool, error) {
	if editions.JKPlayerURL(host.Kind, host.URL) {
		doc, err := client.GetHTML(ctx, host.URL, time.Minute)
		if err != nil {
			return false, err
		}
		return hasPlayer(doc, host.Kind), nil
	}
	if host.Kind != "mega" {
		return false, nil
	}
	file, err := url.Parse(host.URL)
	if err != nil {
		return false, nil
	}
	info, err := client.MEGAFileInfo(ctx, path.Base(file.Path))
	if err != nil {
		return false, err
	}
	block, nonce, ok := fileKey(file.Fragment)
	if !ok || !mp4Attributes(info.Attributes, block) {
		return false, nil
	}
	prefix, err := client.MEGAPrefix(ctx, info.Transfer)
	if err != nil {
		return false, err
	}
	cipher.NewCTR(block, nonce).XORKeyStream(prefix, prefix)
	return string(prefix[4:8]) == "ftyp", nil
}

// playerPage records what a first-party player page needs to show a video.
type playerPage struct {
	dplayer, loader, stage, configured, videoSource bool
}

func readPlayerPage(doc *html.Node) playerPage {
	var page playerPage
	for node := range doc.Descendants() {
		switch node.Data {
		case "div":
			id := htmlnode.Attribute(node, "id")
			page.loader = page.loader || id == "hlsload"
			page.stage = page.stage || id == "mse"
		case "script":
			page.readScript(node)
		case "source":
			page.videoSource = page.videoSource || node.Parent != nil && node.Parent.Data == "video" &&
				strings.HasPrefix(htmlnode.Attribute(node, "src"), "https://")
		}
	}
	return page
}

func (p *playerPage) readScript(node *html.Node) {
	if source := htmlnode.Attribute(node, "src"); source != "" {
		p.dplayer = p.dplayer || strings.HasPrefix(source, "https://cdn.jkdesa.com/assets/dplayer-")
		return
	}
	p.configured = p.configured || strings.Contains(htmlnode.TextContent(node), "new DPlayer(")
}

func hasPlayer(doc *html.Node, kind string) bool {
	page := readPlayerPage(doc)
	switch kind {
	case "jk-desu":
		return page.dplayer && page.loader
	case "jk-magi":
		return page.videoSource
	case "jk-tengu":
		// Until JKAnime has prepared the video, Tengu shows only a queue notice.
		return page.dplayer && page.stage && page.configured
	default:
		return false
	}
}

// MEGA's shared-file key contains two halves whose XOR is the AES key for its
// file attributes. The second half also carries the nonce for CTR file data.
func fileKey(fragment string) (cipher.Block, []byte, bool) {
	key, err := base64.RawURLEncoding.Strict().DecodeString(fragment)
	if err != nil || len(key) != 32 {
		return nil, nil, false
	}
	for i := range aes.BlockSize {
		key[i] ^= key[i+aes.BlockSize]
	}
	block, _ := aes.NewCipher(key[:aes.BlockSize])
	nonce := make([]byte, aes.BlockSize)
	copy(nonce, key[aes.BlockSize:aes.BlockSize+8])
	return block, nonce, true
}

func mp4Attributes(attrs string, block cipher.Block) bool {
	encrypted, err := base64.RawURLEncoding.DecodeString(attrs)
	if err != nil || len(encrypted) == 0 || len(encrypted)%aes.BlockSize != 0 {
		return false
	}
	cipher.NewCBCDecrypter(block, make([]byte, aes.BlockSize)).CryptBlocks(encrypted, encrypted)
	data, ok := bytes.CutPrefix(bytes.TrimRight(encrypted, "\x00"), []byte("MEGA"))
	var info struct {
		Name string `json:"n"`
	}
	return ok && json.Unmarshal(data, &info) == nil && strings.EqualFold(path.Ext(info.Name), ".mp4")
}
