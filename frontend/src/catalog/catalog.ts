import { getJSON } from '../shared/api'
import { t } from '../shared/i18n'
import type { PublishedCount } from './card'
import { writeFilter, type CatalogFilter } from './filters'
import { animePath } from './identity'

export interface Anime {
  id: string
  title: string
  cover: string
  description: string
  format: string
  status?: string
  startDate: string
  episodeCount?: number
}

export interface Synopsis {
  text: string
  url: string
}

export interface CatalogPage {
  entries: Anime[]
  officialEntries?: Anime[]
  page: number
  total: number
  hasNext: boolean
  /** The published episodes already known for the entries, by ID. */
  published?: Record<string, PublishedCount>
}

export const pageSize = 20

export function getCatalog(query: string, page: number, filter: CatalogFilter | undefined, signal: AbortSignal) {
  // A fixed parameter order gives each listing a single cache entry.
  const params = new URLSearchParams({ page: String(page) })
  if (query.trim()) params.set('q', query.trim())
  writeFilter(params, filter)
  return getJSON<CatalogPage>('/api/catalog?' + params, signal)
}

export function getAnime(id: string, signal: AbortSignal) {
  return getJSON<Anime>(animePath(id), signal)
}

const formats: Record<string, [string, string]> = {
  tv: ['Serie TV', 'Sèrie de TV'], movie: ['Película', 'Pel·lícula'], special: ['Especial', 'Especial'],
  ona: ['ONA', 'ONA'], ova: ['OVA', 'OVA'], music: ['Vídeo musical', 'Vídeo musical'],
}

export function formatName(format: string) {
  const label = formats[format.toLowerCase()]
  return label ? t(...label) : format
}

export function formatType(anime: Pick<Anime, 'format'>) {
  return formatName(anime.format)
}

/** What an entry is and the year it premiered, as far as it says. */
export function formatAndYear(anime: Pick<Anime, 'format' | 'startDate'>) {
  const year = /^\d{4}/.exec(anime.startDate)?.[0]
  return [formatType(anime), year].filter(Boolean).join(' · ')
}
