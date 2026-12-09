package playback

import (
	"testing"

	"github.com/adelylria/animenow/backend/editions"
)

func TestJKPlayersStayInTheirEpisodeFrames(t *testing.T) {
	const root = "https://jkanime.net/jkplayer/"
	const query = "?e=example.part&t=1234567890abcdef1234567890abcdef"
	const desu = root + "um" + query + "&op=MQ=="
	const magi = root + "umv" + query
	for _, tc := range []struct {
		provider, kind, url string
		ok                  bool
	}{
		{"jkanime", "jk-desu", desu, true},
		{"jkanime", "jk-magi", magi, true},
		{"jkanime", "jk-desu", magi, false},
		{"jkanime", "jk-magi", root + "c1" + query, false},
		{"jkanime", "external", magi, false},
		{"fansubscat", "jk-desu", desu, false},
		{"jkanime", "iframe", magi, false},
	} {
		e := editions.Edition{ID: "edition", Provider: tc.provider, Episode: "1", Audio: "ja", Language: "es",
			Host: editions.Host{Kind: tc.kind, URL: tc.url}}
		if got := playable(e); got != tc.ok || ExternalURL(tc.url) {
			t.Errorf("%s %s: playable = %t, external = %t", tc.provider, tc.kind, got, ExternalURL(tc.url))
		}
	}
}
