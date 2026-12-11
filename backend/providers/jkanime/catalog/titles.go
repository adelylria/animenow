package catalog

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/adelylria/animenow/backend/catalog"
)

var ordinalSeason = regexp.MustCompile(`\b([1-9][0-9]?)(?:st|nd|rd|th)-season\b`)
var numberedEdition = regexp.MustCompile(`\b(season|part)-?([1-9][0-9]?)\b`)
var romanSeasons = map[string]string{
	"ii": "2", "iii": "3", "iv": "4", "vi": "6", "vii": "7", "viii": "8", "ix": "9",
}

// The catalogs place film labels differently: "Gekijouban X", "X Movie 3:
// Subtitle" and "X: The Movie! Subtitle" all name the film "X Subtitle".
var (
	filmPrefix = regexp.MustCompile(`^(?:gekijou?ban|eiga)-`)
	filmNumber = regexp.MustCompile(`-(?:the-)?movie(?:-[0-9]{1,2})?-`)
	filmSuffix = regexp.MustCompile(`-(?:the-)?movie$`)
	// Likewise "X OVA: Subtitle" names the OVA "X Subtitle". A final label
	// stays, as it tells an OVA apart from the series of the same name.
	bonusLabel = regexp.MustCompile(`-(?:ova|oad)-`)
)

// Long vowels are romanized with or without a repeated letter.
var longVowels = strings.NewReplacer("ou", "o", "uu", "u", "oo", "o")

// Either catalog may add a "(TV)" label anywhere in a title.
var tvLabel = regexp.MustCompile(`(?i)\s*\(tv\)`)

// A subtitle follows a colon or a spaced dash.
var subtitleMarks = [...]string{":", " - ", " – ", " — "}

// A stylized word may be followed by its reading, as in "Shadowverse F
// (Flame)" or "r=1-sinθ (Heart)", and the other catalog may keep only that.
var stylizedReading = regexp.MustCompile(`(\S+) *\(([^()]*\pL[^()]*)\)$`)

// Loose forms also accept labels that describe the same release differently,
// and a final word in the singular or the plural.
var (
	bonusRelease  = regexp.MustCompile(`-(?:ovas?|oads?)$`)
	editionNumber = regexp.MustCompile(`\b(?:season|part)-([1-9][0-9]?)\b`)
	pluralEnd     = regexp.MustCompile(`([a-z]{3,})s$`)
)

// Short loose forms, such as an abbreviation or a bare number, are too common.
const minLooseKey = 6

func titleWords(title string) string {
	title = tvLabel.ReplaceAllString(title, "")
	// One-half can appear as a single character or as a fraction in titles.
	slug := ordinalSeason.ReplaceAllString(matchSlug(strings.ReplaceAll(title, "½", "1/2")), "season-$1")
	slug = seasonSuffix(releaseWords(slug))
	return romanized(numberedEdition.ReplaceAllString(slug, "$1-$2"))
}

func releaseWords(slug string) string {
	slug = bonusLabel.ReplaceAllString(filmPrefix.ReplaceAllString(slug, ""), "-")
	slug = filmSuffix.ReplaceAllString(filmNumber.ReplaceAllString(slug, "-"), "")
	for _, suffix := range []string{"-tokubetsu-hen", "-special-episodes", "-specials"} {
		if stem, ok := strings.CutSuffix(slug, suffix); ok {
			return stem + "-special"
		}
	}
	return slug
}

// Publishers sometimes use a terminal number in place of a season label.
func seasonSuffix(slug string) string {
	separator := strings.LastIndexByte(slug, '-')
	if separator < 0 {
		return slug
	}
	stem, suffix := slug[:separator], slug[separator+1:]
	if number := romanSeasons[suffix]; number != "" {
		return strings.TrimSuffix(stem, "-season") + "-season-" + number
	}
	if len(suffix) == 1 && suffix[0] >= '2' && suffix[0] <= '9' && canEndInSeason(stem) {
		return stem + "-season-" + suffix
	}
	return slug
}

func canEndInSeason(stem string) bool {
	word := stem[strings.LastIndexByte(stem, '-')+1:]
	switch word {
	case "season", "part", "chapter", "volume", "episode", "cour", "movie", "film", "ova", "ona", "special":
		return false
	}
	last := word[len(word)-1]
	return last < '0' || last > '9'
}

// romanized writes each long vowel as one letter and the particle "wo" as "o",
// as either catalog may spell them the other way.
func romanized(slug string) string {
	words := strings.Split(slug, "-")
	for i, word := range words {
		if word == "wo" {
			words[i] = "o"
			continue
		}
		for next := longVowels.Replace(word); next != word; next = longVowels.Replace(word) {
			word = next
		}
		words[i] = word
	}
	return strings.Join(words, "-")
}

func yearlessWords(title, premiereYear string) string {
	slug := titleWords(title)
	if premiereYear != "" {
		slug = strings.TrimSuffix(slug, "-"+premiereYear)
	}
	return slug
}

func titleKey(title, premiereYear string) string {
	return strings.ReplaceAll(yearlessWords(title, premiereYear), "-", "")
}

// titleEvidence grades how a title names a catalog entry.
type titleEvidence int

const (
	noTitle titleEvidence = iota
	// partialTitle matches only after relaxing a label or shortening a title.
	partialTitle
	// knownTitle matches one of the entry's alternate titles.
	knownTitle
	// sameTitle matches the entry's own title, or two of its titles.
	sameTitle
)

// titleKeys holds the comparable forms of the titles of one catalog entry.
type titleKeys struct {
	year string
	// exact[0] is the entry's own title.
	exact []string
	loose []looseTitle
}

func animeTitleKeys(anime catalog.Anime, premiereYear string) titleKeys {
	keys := titleKeys{year: premiereYear, exact: []string{titleKey(anime.Title, premiereYear)}}
	for _, title := range append([]string{anime.Title}, anime.AlternateTitles...) {
		if key := titleKey(title, premiereYear); key != "" && !slices.Contains(keys.exact, key) {
			keys.exact = append(keys.exact, key)
		}
		keys.loose = append(keys.loose, looseForms(title, premiereYear))
	}
	return keys
}

// listingTier ranks a title from a shared listing. A listing only suggests a
// series page, which must still confirm the match.
func (k titleKeys) listingTier(title string) titleEvidence {
	key := titleKey(title, k.year)
	switch {
	case key == "":
		return noTitle
	case key == k.exact[0]:
		return sameTitle
	case slices.Contains(k.exact[1:], key):
		return knownTitle
	case k.partial(title):
		return partialTitle
	}
	return noTitle
}

// pageEvidence grades a series page by its main title and its aliases.
func (k titleKeys) pageEvidence(primary string, aliasKnown bool, names []string) titleEvidence {
	primaryKnown := slices.Contains(k.exact, primary)
	switch {
	case primary == k.exact[0] || primaryKnown && aliasKnown:
		return sameTitle
	case primaryKnown || aliasKnown:
		return knownTitle
	case slices.ContainsFunc(names, k.partial):
		return partialTitle
	}
	return noTitle
}

func (k titleKeys) partial(title string) bool {
	return slices.ContainsFunc(k.loose, looseForms(title, k.year).matches)
}

// looseTitle relaxes what the catalogs disagree on: an OVA listed as a
// special, an unnumbered first part, "Part 2" for "2" and a plural final word.
// Its variants keep the main title and the subtitle, as either may be
// omitted, and the reading of a stylized final word.
type looseTitle struct {
	whole    string
	variants []string
}

func looseForms(title, premiereYear string) looseTitle {
	forms := looseTitle{whole: looseKey(title, premiereYear)}
	variants := []string{readingTitle(title)}
	for _, mark := range subtitleMarks {
		if main, subtitle, ok := strings.Cut(title, mark); ok {
			variants = append(variants, main, subtitle)
		}
	}
	for _, variant := range variants {
		if key := looseKey(variant, premiereYear); key != "" && key != forms.whole && !slices.Contains(forms.variants, key) {
			forms.variants = append(forms.variants, key)
		}
	}
	return forms
}

// readingTitle writes a final stylized word as the reading that follows it, or
// returns "" when the title has none.
func readingTitle(title string) string {
	title = strings.TrimSpace(tvLabel.ReplaceAllString(title, ""))
	match := stylizedReading.FindStringSubmatchIndex(title)
	if match == nil || !isStylized(title[match[2]:match[3]]) {
		return ""
	}
	return title[:match[2]] + title[match[4]:match[5]]
}

// isStylized reports a lone character or a word written with digits or
// symbols. Final exclamation marks and the like are ordinary punctuation.
func isStylized(word string) bool {
	word = strings.TrimRight(word, "!?.,")
	return utf8.RuneCountInString(word) == 1 || strings.ContainsFunc(word, func(r rune) bool {
		return !unicode.IsLetter(r) && r != '\'' && r != '-'
	})
}

func looseKey(title, premiereYear string) string {
	slug := bonusRelease.ReplaceAllString(yearlessWords(title, premiereYear), "-special")
	slug = editionNumber.ReplaceAllString(slug, "$1")
	if stem, ok := strings.CutSuffix(slug, "-1"); ok && strings.ContainsFunc(stem, unicode.IsLetter) {
		slug = stem
	}
	key := strings.ReplaceAll(pluralEnd.ReplaceAllString(slug, "$1"), "-", "")
	if utf8.RuneCountInString(key) < minLooseKey {
		return ""
	}
	return key
}

// matches compares whole titles, or one whole title with a variant of the
// other. Two shared variants are not enough: a franchise name or a generic
// subtitle such as "Final Season" can name different series.
func (t looseTitle) matches(other looseTitle) bool {
	return t.whole != "" && (t.whole == other.whole || slices.Contains(other.variants, t.whole)) ||
		other.whole != "" && slices.Contains(t.variants, other.whole)
}
