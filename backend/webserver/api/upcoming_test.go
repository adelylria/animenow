package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/episodeindex"
	jkplayback "github.com/adelylria/animenow/backend/providers/jkanime/playback"
)

func TestUpcomingEpisodesResolvesEachSeriesOnceAndKeepsFailuresApart(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]int{}
	handler := upcomingEpisodes(func(_ context.Context, id, after string) (episodeindex.Upcoming, error) {
		mu.Lock()
		calls[id+"@"+after]++
		mu.Unlock()
		switch id {
		case "7442":
			return episodeindex.Upcoming{Episode: &jkplayback.Chapter{Number: "13", Title: "Next"}, Latest: "25"}, nil
		case "3cat:75816":
			return episodeindex.Upcoming{Latest: "2"}, nil
		default:
			return episodeindex.Upcoming{}, catalog.ErrUnavailable
		}
	})
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/episode-index/upcoming?items=7442@12,3cat:75816@2,jk:one-piece@,7442@12", nil))
	var rows map[string]upcomingItem
	if err := json.Unmarshal(res.Body.Bytes(), &rows); res.Code != http.StatusOK || err != nil {
		t.Fatalf("upcoming returned %d %s", res.Code, res.Body)
	}
	if next := rows["7442@12"]; next.Episode == nil || next.Episode.Number != "13" || next.Latest != "25" || next.Unavailable {
		t.Errorf("series with a next episode = %+v", next)
	}
	if caughtUp := rows["3cat:75816@2"]; caughtUp.Episode != nil || caughtUp.Latest != "2" || caughtUp.Unavailable {
		t.Errorf("caught-up series = %+v", caughtUp)
	}
	if failed := rows["jk:one-piece@"]; !failed.Unavailable || failed.Episode != nil {
		t.Errorf("failed series = %+v", failed)
	}
	if len(rows) != 3 || calls["7442@12"] != 1 {
		t.Errorf("rows = %+v, calls = %v", rows, calls)
	}
}

func TestUpcomingEpisodesRejectsInvalidBatches(t *testing.T) {
	handler := upcomingEpisodes(func(context.Context, string, string) (episodeindex.Upcoming, error) {
		t.Error("an invalid batch reached the index")
		return episodeindex.Upcoming{}, nil
	})
	for _, items := range []string{
		"", "7442", "7442@01", "07442@1", "jk:One-Piece@1", "3cat:075816@1", "7442@1,,7442@2",
		strings.Repeat("7442@1,", maxUpcomingBatch) + "7442@2",
	} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/episode-index/upcoming?items="+items, nil))
		if res.Code != http.StatusBadRequest {
			t.Errorf("accepted invalid batch %q: %d %s", items, res.Code, res.Body)
		}
	}
}
