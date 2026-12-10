package trescat

import (
	"context"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/youtube"
)

// Match individual 3Cat videos to the corresponding full episode on SX3's
// YouTube channel. The listings and the embedding permission are fetched live.
var sx3YouTubeVideos = map[int]string{
	6397189: "w57XU6mTD64", // Valentina, T1xC1
	6397190: "o7wupOSavcY",
	6397420: "rSaaDKTVS2M",
	6397422: "4u_dwAdUebQ",
	6397629: "EOaXqIbmsHI",
	6398855: "_7hYbhYOPEQ",
}

func officialEditions(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, number string) ([]editions.Edition, error) {
	chapters, err := OfficialEpisodes(ctx, client, anime.ID)
	if err != nil {
		return nil, err
	}
	items := make([]editions.Edition, 0, len(chapters))
	for _, chapter := range chapters {
		if number != "" && chapter.Number != number {
			continue
		}
		original := officialEdition(anime, chapter.Number, chapter.VideoID, chapter.PageURL)
		original.EpisodeTitle = chapter.Title
		if youtubeID := sx3YouTubeVideos[chapter.VideoID]; youtubeID != "" {
			watchURL := youtube.WatchPrefix + youtubeID
			video := original
			video.ID = youtube.SX3EditionPrefix + youtubeID
			video.Group = "SX3"
			video.PageURL = watchURL
			video.Host.URL = watchURL
			items = append(items, video)
		}
		items = append(items, original)
	}
	return items, nil
}
