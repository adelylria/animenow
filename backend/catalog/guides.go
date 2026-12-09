package catalog

import (
	"errors"
	"time"

	"github.com/adelylria/animenow/backend/providerhttp"
)

const (
	GuideTTL   = 3 * time.Hour
	MappingTTL = 24 * time.Hour
)

var (
	ErrInvalidInput = providerhttp.ErrInvalidInput
	ErrNotFound     = providerhttp.ErrNotFound
	ErrRateLimited  = providerhttp.ErrRateLimited
	ErrUnavailable  = providerhttp.ErrUnavailable
)

func EpisodeSlice(all []Episode, page int, attribution string) EpisodePage {
	offset := min((page-1)*PageSize, len(all))
	end := min(offset+PageSize, len(all))
	return EpisodePage{Page: page, Total: len(all), HasNext: end < len(all), Episodes: all[offset:end], URL: attribution}
}

func EmptyGuide(page int) EpisodePage {
	return EpisodePage{
		Page: page, Episodes: []Episode{},
		Message:   "Esta guía no tiene una correspondencia confirmada para la obra.",
		MessageCa: "Aquesta guia no té una correspondència confirmada per a l’obra.",
	}
}

func MappedLookupError(page int, err error) (EpisodePage, error) {
	if errors.Is(err, ErrNotFound) {
		return EmptyGuide(page), nil
	}
	return EpisodePage{}, err
}
