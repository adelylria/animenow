export function isJKAnimeID(id?: string) {
  return id !== undefined && /^jk:[a-z0-9][a-z0-9_-]{0,255}$/.test(id)
}

export function isThreeCatID(id: string) {
  return /^3cat:[1-9]\d*$/.test(id)
}

export function animePath(id: string) {
  return '/api/anime/' + encodeURIComponent(id)
}

// JKAnime publishes the episode number as a URL segment, including decimal zeroes.
export function episodeNumber(animeID: string, value: string) {
  return isJKAnimeID(animeID) ? value : String(Number(value))
}
