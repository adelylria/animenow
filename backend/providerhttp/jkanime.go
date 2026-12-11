package providerhttp

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

var jkSeriesAddress = regexp.MustCompile(`^https://jkanime\.net/[a-z0-9][a-z0-9_-]{0,255}/$`)
var jkEpisodeNumber = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})(\.[0-9]{1,3})?$`)

// JKChapterIndex submits only the provider's published, read-only episode
// index form. A private, anonymous cookie jar pairs it with the series page.
func (s *Client) JKChapterIndex(ctx context.Context, seriesURL, id, token string, page int, dest any) error {
	if page < 1 || page > 100000 {
		return ErrInvalidInput
	}
	return s.jkChapterForm(ctx, seriesURL, id, token, "episodes", strconv.Itoa(page), dest)
}

func (s *Client) JKChapterSearch(ctx context.Context, seriesURL, id, token, number string, dest any) error {
	if !jkEpisodeNumber.MatchString(number) {
		return ErrInvalidInput
	}
	return s.jkChapterForm(ctx, seriesURL, id, token, "search_episode", number, dest)
}

// JKCharacters submits the read-only form of the characters tab of a series.
// The provider answers it with an empty body when it lists no characters.
func (s *Client) JKCharacters(ctx context.Context, seriesURL, id, token string, dest any) error {
	series, err := jkFormSeries(seriesURL, id, token)
	if err != nil {
		return err
	}
	format := requestFormat{
		payload: url.Values{"anime": {series}, "_token": {token}}.Encode(), referer: seriesURL, emptyList: true,
	}
	body, err := s.fetch(ctx, "https://jkanime.net/ajax/personajes?"+series, 12*time.Hour, format)
	return decode(body, err, dest)
}

func (s *Client) jkChapterForm(ctx context.Context, seriesURL, id, token, form, value string, dest any) error {
	series, err := jkFormSeries(seriesURL, id, token)
	if err != nil {
		return err
	}
	format := requestFormat{payload: url.Values{"_token": {token}}.Encode(), referer: seriesURL}
	address := "https://jkanime.net/ajax/" + form + "/" + series + "/" + value
	body, err := s.fetch(ctx, address, 15*time.Minute, format)
	return decode(body, err, dest)
}

// jkFormSeries checks what a series page gives its forms and returns the
// series number.
func jkFormSeries(seriesURL, id, token string) (string, error) {
	numericID, err := strconv.ParseUint(id, 10, 32)
	if !jkSeriesAddress.MatchString(seriesURL) || err != nil || numericID == 0 || token == "" || len(token) > 256 {
		return "", ErrInvalidInput
	}
	return strconv.FormatUint(numericID, 10), nil
}
