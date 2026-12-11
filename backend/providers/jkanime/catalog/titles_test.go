package catalog

import (
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
)

func TestTitleKeyIgnoresSpellingDifferences(t *testing.T) {
	for _, tc := range []struct{ publisher, catalog string }{
		{"Made in Abyss Movie 3: Fukaki Tamashii no Reimei", "Made in Abyss: Fukaki Tamashii no Reimei"},
		{"Wonderful Precure! Movie: Dokidoki Game no Sekai de Daibouken!", "Wonderful Precure! The Movie! Dokidoki♡Game no Sekai de Daibouken!"},
		{"High School Fleet Movie", "Gekijouban High School Fleet"},
		{"Overlord Movie 3: Sei Oukoku-hen", "Overlord: Sei Oukoku-hen"},
		{"Housekishou Richard-shi no Nazo Kantei", "Housekisho Richard-shi no Nazo Kantei"},
		{"Sayounara Ryuusei, Konnichiwa Jinsei", "Sayonara Ryuusei Konnichiwa Jinsei"},
		{"Dungeon ni Deai wo Motomeru no wa Machigatteiru Darou ka V", "Dungeon ni Deai o Motomeru no wa Machigatteiru Darou ka V"},
		{"Battle Spirits [Re]: Zekkai no Kuu", "Battle Spirits [Re] Zekkai No Ku"},
		{"Pokemon Horizons", "Pokémon Horizons"},
		{"Hunter x Hunter", "Hunter×Hunter"},
		{"Elf-san wa Yaserarenai. Specials", "Elf-san wa Yaserarenai. Special"},
		{"Crónica Astral 1/2 2nd Season (2026)", "Crónica Astral ½ II"},
		{"Magia Record: Mahou Shoujo Madoka Magica Gaiden 2nd Season", "Magia Record: Mahou Shoujo Madoka☆Magica Gaiden (TV) 2nd Season"},
		{"SK∞ OVA: Extra Part", "SK∞ Extra Part"},
	} {
		if publisher, other := titleKey(tc.publisher, "2026"), titleKey(tc.catalog, "2026"); publisher != other {
			t.Errorf("%q → %q, %q → %q", tc.publisher, publisher, tc.catalog, other)
		}
	}
}

func TestTitleKeyKeepsDistinctReleases(t *testing.T) {
	for _, tc := range []struct{ first, second string }{
		{"Made in Abyss Movie 3: Fukaki Tamashii no Reimei", "Made in Abyss Movie 2: Hourou Suru Tasogare"},
		{"Comet Gear OVA", "Comet Gear Specials"},
		{"Comet Gear OVA", "Comet Gear"},
		{"Comet Gear Part 2", "Comet Gear 2nd Season"},
		{"Comet Gear Kanketsu-hen 1", "Comet Gear Kanketsu-hen 2"},
		{"Comet Gear: Final Season", "Comet Gear"},
	} {
		if titleKey(tc.first, "") == titleKey(tc.second, "") {
			t.Errorf("%q and %q share the key %q", tc.first, tc.second, titleKey(tc.first, ""))
		}
	}
}

func TestPartialTitlesNeedOneWholeTitle(t *testing.T) {
	for _, tc := range []struct {
		catalog, publisher string
		want               bool
	}{
		{"Kekkon Suru tte, Hontou desu ka: 365 Days To The Wedding", "Kekkon suru tte, Hontou desu ka", true},
		{"Sensha Isu: TANK CHAIR", "Tank Chair", true},
		{"Kyouran Reijou Nia Liston", "Kyouran Reijou Nia Liston: Kyou no Kizu", true},
		{"Houkago Shounen Hanako-kun 2", "Houkago Shounen Hanako-kun Part 2", true},
		{"Love Live! Nijigasaki: Kanketsu-hen 1", "Love Live! Nijigasaki: Kanketsu-hen", true},
		{"Chuubyou Gekihatsu Boy OVA", "Chuubyou Gekihatsu Boy Special", true},
		{"Tian Guan Cifu Short Film", "Tian Guan Cifu Short Films", true},
		{"Magia Record: Madoka Gaiden (TV) 2nd Season", "Magia Record: Madoka Gaiden 2nd Season - Kakusei Zenya", true},
		{"Magia Record: Madoka Gaiden (TV) 2nd Season", "Magia Record: Madoka Gaiden (TV)", false},
		{"Shadowverse F (Flame)", "Shadowverse Flame", true},
		{"Rikei ga Koi ni Ochita no de Shoumei shitemita. r=1-sinθ (Heart)", "Rikei ga Koi ni Ochita no de Shoumei shitemita. Heart", true},
		{"Shadowverse F (Flame)", "Shadowverse", false},
		{"Comet Gear Academia (ONA)", "Comet Gear ONA", false},
		{"Comet Gear Daisakusen! (Movie)", "Comet Gear Movie", false},
		{"Sword Art Online: Alicization", "Sword Art Online: Progressive", false},
		{"Comet Gear: The Final Season", "Star Gear: The Final Season", false},
		{"BNA", "BNA: Brand New Animal", false},
		{"Comet Gear Season 2 Part 2", "Comet Gear Season 2 Part 1", false},
	} {
		keys := animeTitleKeys(catalog.Anime{Title: tc.catalog}, "2026")
		if got := keys.partial(tc.publisher); got != tc.want {
			t.Errorf("%q with %q: partial %t, want %t", tc.catalog, tc.publisher, got, tc.want)
		}
	}
}

func TestListingTierPrefersStrongerEvidence(t *testing.T) {
	keys := animeTitleKeys(catalog.Anime{Title: "Suisei no Kiseki: Hoshi no Uta", AlternateTitles: []string{"Comet Miracle"}}, "2026")
	for title, want := range map[string]titleEvidence{
		"Suisei no Kiseki: Hoshi no Uta": sameTitle,
		"Comet Miracle":                  knownTitle,
		"Suisei no Kiseki":               partialTitle,
		"Hoshi no Kiseki":                noTitle,
		"":                               noTitle,
	} {
		if got := keys.listingTier(title); got != want {
			t.Errorf("%q: tier %d, want %d", title, got, want)
		}
	}
}
