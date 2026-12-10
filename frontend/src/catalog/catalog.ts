import { getJSON } from '../shared/api'
import { t } from '../shared/i18n'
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
}

export const pageSize = 20

export function getCatalog(query: string, page: number, signal: AbortSignal) {
  const params = new URLSearchParams({ page: String(page) })
  if (query.trim()) params.set('q', query.trim())
  return getJSON<CatalogPage>('/api/catalog?' + params, signal)
}

export function getAnime(id: string, signal: AbortSignal) {
  return getJSON<Anime>(animePath(id), signal)
}

const formats: Record<string, [string, string]> = {
  tv: ['Serie TV', 'Sèrie de TV'], movie: ['Película', 'Pel·lícula'], special: ['Especial', 'Especial'],
  ona: ['ONA', 'ONA'], ova: ['OVA', 'OVA'], music: ['Vídeo musical', 'Vídeo musical'],
}

export function formatType(anime: Anime) {
  const label = formats[anime.format.toLowerCase()]
  return label ? t(...label) : anime.format
}

export function formatAndYear(anime: Anime) {
  const year = /^\d{4}/.exec(anime.startDate)?.[0]
  return [formatType(anime), year].filter(Boolean).join(' · ')
}
