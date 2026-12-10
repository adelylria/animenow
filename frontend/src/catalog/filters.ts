import { getLocale, t } from '../shared/i18n'

/** Narrows the directory. Values are the ones the server accepts. */
export interface CatalogFilter {
  format?: string
  genre?: string
  year?: string
}

export const filterFormats = ['tv', 'movie', 'ova', 'ona', 'special'] as const

// Kitsu's most used categories, leaving out adult ones.
const genres: Record<string, [string, string]> = {
  action: ['Acción', 'Acció'], adventure: ['Aventura', 'Aventura'], comedy: ['Comedia', 'Comèdia'],
  drama: ['Drama', 'Drama'], fantasy: ['Fantasía', 'Fantasia'], historical: ['Histórico', 'Històric'],
  horror: ['Terror', 'Terror'], isekai: ['Isekai', 'Isekai'], kids: ['Infantil', 'Infantil'],
  magic: ['Magia', 'Màgia'], 'martial-arts': ['Artes marciales', 'Arts marcials'], mecha: ['Mecha', 'Mecha'],
  music: ['Música', 'Música'], mystery: ['Misterio', 'Misteri'], psychological: ['Psicológico', 'Psicològic'],
  romance: ['Romance', 'Romàntic'], 'school-life': ['Vida escolar', 'Vida escolar'],
  'science-fiction': ['Ciencia ficción', 'Ciència-ficció'], seinen: ['Seinen', 'Seinen'], shoujo: ['Shoujo', 'Shoujo'],
  shounen: ['Shounen', 'Shounen'], 'slice-of-life': ['Recuentos de la vida', 'Vida quotidiana'],
  sports: ['Deportes', 'Esports'], supernatural: ['Sobrenatural', 'Sobrenatural'], thriller: ['Suspense', 'Suspens'],
}

const firstYear = 1960

/** Genres sorted by their name in the interface language. */
export function genreChoices() {
  const locale = getLocale()
  return Object.entries(genres).map(([slug, names]) => [slug, t(...names)] as const)
    .sort((a, b) => a[1].localeCompare(b[1], locale))
}

/** Release years from the next one back to the oldest offered. */
export function yearChoices() {
  const last = new Date().getFullYear() + 1
  return Array.from({ length: last - firstYear + 1 }, (_, i) => String(last - i))
}

function validYear(value: string) {
  const year = Number(value)
  return /^\d{4}$/.test(value) && year >= firstYear && year <= new Date().getFullYear() + 1
}

/** Reads the filter of an address, dropping values the directory does not offer. */
export function readFilter(params: URLSearchParams): CatalogFilter | undefined {
  const format = params.get('format') ?? ''
  const genre = params.get('genre') ?? ''
  const year = params.get('year') ?? ''
  const filter: CatalogFilter = {}
  if ((filterFormats as readonly string[]).includes(format)) filter.format = format
  if (Object.hasOwn(genres, genre)) filter.genre = genre
  if (validYear(year)) filter.year = year
  return Object.keys(filter).length ? filter : undefined
}

/** Adds a filter in a fixed order, so the same filter always makes the same address. */
export function writeFilter(params: URLSearchParams, filter?: CatalogFilter) {
  for (const key of ['format', 'genre', 'year'] as const) {
    const value = filter?.[key]
    if (value) params.set(key, value)
  }
}
