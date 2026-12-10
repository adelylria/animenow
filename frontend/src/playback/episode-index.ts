import { animePath, episodeNumber } from '../catalog/identity'
import type { Synopsis } from '../catalog/catalog'
import type { SeriesContext } from '../library/series'
import { getJSON } from '../shared/api'
import { watchedHistory } from './history'

export interface EpisodeIndexEntry {
  number: string
  title?: string
  thumbnail?: string
}

export interface EpisodeIndexPage {
  page: number
  pages: number
  pageSize: number
  total: number
  latest: string
  episodes: EpisodeIndexEntry[]
  synopsis?: Synopsis
  publisherId?: string
  slug?: string
}

// Keep real page membership so opening a card can restore the same range in
// the sidebar, including series with fractional or missing episode numbers.
export function episodeIndexSource(animeID: string, lifetime: AbortSignal, series: SeriesContext) {
  const base = animePath(animeID) + '/episode-index?'
  const pages = new Map<number, { data: EpisodeIndexPage; expires: number }>()

  async function request(query: string, signal: AbortSignal) {
    const data = await getJSON<EpisodeIndexPage>(base + query, signal)
    series.learn(data)
    return data
  }

  async function loadPage(page: number, signal: AbortSignal) {
    const data = await request('page=' + page, signal)
    if (data.page > 0) pages.set(data.page, { data, expires: Date.now() + 60_000 })
    if (pages.size > 24) pages.delete(pages.keys().next().value!)
    return data
  }

  async function loadEpisode(number: string, signal: AbortSignal) {
    signal.throwIfAborted()
    for (const { data, expires } of pages.values()) {
      if (expires > Date.now() && data.episodes.some(episode => episode.number === number)) return data
    }
    return request(String(new URLSearchParams({ number })), signal)
  }

  async function findEpisodePage(number: string, displayed: EpisodeIndexPage | undefined, signal: AbortSignal) {
    const matches = (entry: EpisodeIndexEntry) => entry.number === number
    if (displayed?.episodes.some(matches)) return { page: displayed, matched: true }

    const found = await loadEpisode(number, signal)
    signal.throwIfAborted()
    const row = found.episodes.find(matches)
    if (!row) {
      const page = displayed ?? (found.total > 0 ? await loadPage(1, signal) : found)
      return { page, matched: false }
    }

    // Complete a known block, preserving an exact match for specials with no confirmed block.
    const expected = Math.min(found.pageSize, found.total - (found.page - 1) * found.pageSize)
    const block = found.page && found.episodes.length !== expected ? await loadPage(found.page, signal) : found
    const page = block.episodes.some(matches) ? block : { ...found, page: 0, episodes: [row] }
    return { page, matched: true }
  }

  return {
    loadPage, findEpisodePage, normalizeNumber: (value: string) => episodeNumber(animeID, value),
    history: watchedHistory(lifetime, series.snapshot),
  }
}
