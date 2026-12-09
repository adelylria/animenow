package catalog

import (
	"strings"

	"github.com/adelylria/animenow/backend/catalog"
)

type combinedPart struct {
	id, slug, premiere string
	episodes           EpisodeRange
}

type combinedSeries struct {
	slug, premiere, format, kitsuFormat string
	parts                               []combinedPart
}

// Kitsu splits these releases into individual records. Each interval uses
// JKAnime's verified chapter numbers, including the offset for Douluo Dalu.
var combinedReleases = [...]combinedSeries{
	{
		// gineiden-anime.com/bddvd.html: three theatrical parts of four episodes.
		slug: "ginga-eiyuu-densetsu-die-neue-these-seiran-1", premiere: "2019-09-27", format: "tv", kitsuFormat: "movie",
		parts: []combinedPart{
			{"13825", "ginga-eiyuu-densetsu-die-neue-these-seiran", "2019-09-27", EpisodeRange{1, 4}},
			{"42352", "ginga-eiyuu-densetsu-die-neue-these-seiran-two", "2019-10-25", EpisodeRange{5, 8}},
			{"42353", "ginga-eiyuu-densetsu-die-neue-these-seiran-three", "2019-11-29", EpisodeRange{9, 12}},
		},
	},
	{
		// shingeki.tv/news/archives/8042 distinguishes the two original specials.
		slug: "shingeki-no-kyojin-the-final-season-kanketsu-hen", premiere: "2023-03-03", format: "special", kitsuFormat: "special",
		parts: []combinedPart{
			{"46038", "shingeki-no-kyojin-the-final-season-part-3", "2023-03-03", EpisodeRange{1, 1}},
			{"47132", "shingeki-no-kyojin-the-final-season-part-4", "2023-11-04", EpisodeRange{2, 2}},
		},
	},
	{
		// JKAnime's episode 1 is episode 27 in Tencent's full-series numbering.
		// The two releases of episode 240 occupy JKAnime chapters 214 and 215.
		slug: "douluo-dalu-2nd-season", premiere: "2018-12-01", format: "ona", kitsuFormat: "ona",
		parts: []combinedPart{
			{"42037", "douluo-dalu-2", "2018-12-01", EpisodeRange{1, 52}},
			{"44607", "douluo-dalu-hao-tian-yang-wei", "2019-11-23", EpisodeRange{53, 65}},
			{"44609", "douluo-dalu-qian-hua-xi-jin", "2020-02-22", EpisodeRange{66, 78}},
			{"44611", "douluo-dalu-xiaowu-juebie", "2020-05-23", EpisodeRange{79, 91}},
			{"44616", "douluo-dalu-xingdou-xian-ji-pian", "2020-08-22", EpisodeRange{92, 104}},
			{"44617", "douluo-dalu-hanhai-qian-kun", "2020-11-21", EpisodeRange{105, 117}},
			{"44624", "douluo-dalu-haishen-zhi-guang", "2021-02-20", EpisodeRange{118, 130}},
			{"44625", "douluo-dalu-shan-yu-yu-lai", "2021-05-22", EpisodeRange{131, 143}},
			{"45032", "douluo-dalu-chongfan-haotian", "2021-08-21", EpisodeRange{144, 156}},
			{"45661", "douluo-dalu-xiaowu-fuhuo", "2021-11-20", EpisodeRange{157, 169}},
			{"46149", "douluo-dalu-feng-qi-tang-men", "2022-02-19", EpisodeRange{170, 182}},
			{"46150", "douluo-dalu-fenghuo-buxi", "2022-05-21", EpisodeRange{183, 185}},
			{"46536", "douluo-dalu-ayin-fuhuo", "2022-06-11", EpisodeRange{186, 188}},
			{"46535", "douluo-dalu-gui-zong-zhi-lu", "2022-07-02", EpisodeRange{189, 191}},
			{"46537", "douluo-dalu-benfu-qianxian", "2022-07-23", EpisodeRange{192, 194}},
			{"46538", "douluo-dalu-di-ying-laixi", "2022-08-13", EpisodeRange{195, 197}},
			{"46539", "douluo-dalu-nu-shi-mo-zhan", "2022-09-03", EpisodeRange{198, 200}},
			{"46557", "douluo-dalu-ji-dong-he-shan", "2022-09-24", EpisodeRange{201, 204}},
			{"46558", "douluo-dalu-tang-men-jueding", "2022-10-27", EpisodeRange{205, 208}},
			{"46813", "douluo-dalu-zhan-gu-zan-yie", "2022-11-19", EpisodeRange{209, 212}},
			{"47595", "douluo-dalu-senlin-shou-ying", "2022-12-17", EpisodeRange{213, 215}},
			{"47596", "douluo-dalu-tianshi-jianglin", "2023-01-06", EpisodeRange{216, 218}},
			{"47597", "douluo-dalu-shenhai-mojing", "2023-01-27", EpisodeRange{219, 221}},
			{"47598", "douluo-dalu-jilang-zhi-zhan", "2023-02-17", EpisodeRange{222, 224}},
			{"47599", "douluo-dalu-haishen-chuancheng", "2023-03-10", EpisodeRange{225, 227}},
			{"47600", "douluo-dalu-qi-qing-kaoyan", "2023-04-01", EpisodeRange{228, 230}},
			{"47601", "douluo-dalu-tang-sancheng-shen", "2023-04-22", EpisodeRange{231, 233}},
			{"47602", "douluo-dalu-wan-xian-geng-xin", "2023-05-13", EpisodeRange{234, 235}},
			{"47603", "douluo-dalu-shuang-shen-zhi-zhan", "2023-05-27", EpisodeRange{236, 238}},
		},
	},
}

var kitsuPartMetadata = map[string]struct {
	premiere     string
	episodeCount int
}{
	"46150": {episodeCount: 13},       // Kitsu counts a longer block that includes separately listed arcs.
	"46535": {premiere: "2022-06-11"}, // Kitsu repeats the previous arc's premiere.
}

// The boolean identifies a mapped Kitsu record even when its current metadata
// cannot confirm the match. In that case the combined series must stay scoped.
func verifiedSeasonPart(anime catalog.Anime) (seasonPart, bool) {
	for _, series := range combinedReleases {
		for _, part := range series.parts {
			if anime.ID != part.id {
				continue
			}
			if anime.CatalogSlug != part.slug || anime.Status != "finished" ||
				!part.matchesKitsuMetadata(anime) || !strings.EqualFold(anime.Format, series.kitsuFormat) {
				return seasonPart{}, true
			}
			return seasonPart{slug: series.slug, premiere: series.premiere, format: series.format, episodes: part.episodes}, true
		}
	}
	return seasonPart{}, false
}

func (p combinedPart) matchesKitsuMetadata(anime catalog.Anime) bool {
	alternate := kitsuPartMetadata[p.id]
	premiereMatches := anime.StartDate == p.premiere || alternate.premiere != "" && anime.StartDate == alternate.premiere
	countMatches := anime.EpisodeCount == p.episodes.Count() || alternate.episodeCount > 0 && anime.EpisodeCount == alternate.episodeCount
	return premiereMatches && countMatches
}
