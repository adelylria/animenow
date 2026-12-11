import { getLocale, t } from '../shared/i18n'

/** Narrows and orders the directory. Values are the ones the server accepts. */
export interface CatalogFilter {
  sort?: string
  format?: string
  genre?: string
  demographic?: string
  status?: string
  year?: string
  season?: string
}

export type FilterField = keyof CatalogFilter

/** The filter's fields in the order of its address and of its pickers. */
export const filterFields: readonly FilterField[] = ['sort', 'format', 'genre', 'demographic', 'status', 'year', 'season']

export const filterFormats = ['tv', 'movie', 'ova', 'ona', 'special'] as const

/** Browsing lists the latest premieres first. A search lists its best matches first. */
export const recentSort = 'recent'

type Names = Record<string, [string, string]>
type Choice = readonly [value: string, text: string]

const sorts: Names = {
  recent: ['Más recientes', 'Més recents'], oldest: ['Más antiguos', 'Més antics'],
  popular: ['Más populares', 'Més populars'], rated: ['Mejor valorados', 'Més ben valorats'],
}

// Kitsu's most used categories, leaving out adult ones.
const genres: Names = {
  action: ['Acción', 'Acció'], adventure: ['Aventura', 'Aventura'], alien: ['Extraterrestres', 'Extraterrestres'],
  comedy: ['Comedia', 'Comèdia'], cooking: ['Cocina', 'Cuina'], cyberpunk: ['Ciberpunk', 'Ciberpunk'],
  demon: ['Demonios', 'Dimonis'], detective: ['Detectives', 'Detectius'], drama: ['Drama', 'Drama'],
  fantasy: ['Fantasía', 'Fantasia'], historical: ['Histórico', 'Històric'], horror: ['Terror', 'Terror'],
  idol: ['Ídolos', 'Ídols'], isekai: ['Isekai', 'Isekai'], magic: ['Magia', 'Màgia'],
  'martial-arts': ['Artes marciales', 'Arts marcials'], mecha: ['Mecha', 'Mecha'], military: ['Militar', 'Militar'],
  music: ['Música', 'Música'], mystery: ['Misterio', 'Misteri'], parody: ['Parodia', 'Paròdia'],
  'post-apocalypse': ['Postapocalíptico', 'Postapocalíptic'], psychological: ['Psicológico', 'Psicològic'],
  romance: ['Romance', 'Romàntic'], samurai: ['Samuráis', 'Samurais'], 'school-life': ['Vida escolar', 'Vida escolar'],
  'science-fiction': ['Ciencia ficción', 'Ciència-ficció'], 'slice-of-life': ['Recuentos de la vida', 'Vida quotidiana'],
  space: ['Espacio', 'Espai'], sports: ['Deportes', 'Esports'], 'super-power': ['Superpoderes', 'Superpoders'],
  supernatural: ['Sobrenatural', 'Sobrenatural'], thriller: ['Suspense', 'Suspens'],
  'time-travel': ['Viajes en el tiempo', 'Viatges en el temps'], vampire: ['Vampiros', 'Vampirs'],
}

// The audience Kitsu files each title under.
const demographics: Names = {
  shounen: ['Shounen', 'Shounen'], shoujo: ['Shoujo', 'Shoujo'], seinen: ['Seinen', 'Seinen'],
  josei: ['Josei', 'Josei'], kids: ['Infantil', 'Infantil'],
}

const statuses: Names = {
  current: ['En emisión', 'En emissió'], finished: ['Finalizados', 'Acabats'], upcoming: ['Próximamente', 'Pròximament'],
}

const seasons: Names = {
  winter: ['Invierno', 'Hivern'], spring: ['Primavera', 'Primavera'], summer: ['Verano', 'Estiu'], fall: ['Otoño', 'Tardor'],
}

// Genres a publisher lists that the directory does not offer.
const otherGenres: Names = {
  cars: ['Coches', 'Cotxes'], dementia: ['Demencia', 'Demència'], ecchi: ['Ecchi', 'Ecchi'], games: ['Juegos', 'Jocs'],
  harem: ['Harem', 'Harem'], hentai: ['Hentai', 'Hentai'], police: ['Policíaco', 'Policíac'],
  'shoujo-ai': ['Shoujo ai', 'Shoujo ai'], 'shounen-ai': ['Shounen ai', 'Shounen ai'], yaoi: ['Yaoi', 'Yaoi'], yuri: ['Yuri', 'Yuri'],
}

function nameIn(key: string, ...tables: Names[]) {
  const table = tables.find(names => Object.hasOwn(names, key))
  return table ? t(...table[key]) : undefined
}

/** The name of a genre or a demographic in the interface language, when it has one. */
export const genreName = (key: string) => nameIn(key, genres, demographics, otherGenres)
export const seasonName = (key: string) => nameIn(key, seasons)

const firstYear = 1960

function named(names: Names): Choice[] {
  return Object.entries(names).map(([value, pair]) => [value, t(...pair)] as const)
}

/** Genres sorted by their name in the interface language. */
export function genreChoices() {
  const locale = getLocale()
  return named(genres).sort((a, b) => a[1].localeCompare(b[1], locale))
}

export const demographicChoices = () => named(demographics)
export const statusChoices = () => named(statuses)
/** Seasons in the order of the year. */
export const seasonChoices = () => named(seasons)

/** The orders besides a listing's own. Only a search can ask for the newest first. */
export function sortChoices(searching: boolean) {
  return named(sorts).filter(([value]) => searching || value !== recentSort)
}

export function sortName(sort: string) {
  const pair = sorts[sort]
  return pair ? t(...pair) : ''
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

const offered: Record<FilterField, (value: string) => boolean> = {
  sort: value => Object.hasOwn(sorts, value),
  format: value => (filterFormats as readonly string[]).includes(value),
  genre: value => Object.hasOwn(genres, value),
  demographic: value => Object.hasOwn(demographics, value),
  status: value => Object.hasOwn(statuses, value),
  year: validYear,
  season: value => Object.hasOwn(seasons, value),
}

/** Reads the filter of an address, dropping values the directory does not offer. */
export function readFilter(params: URLSearchParams): CatalogFilter | undefined {
  const filter: CatalogFilter = {}
  for (const field of filterFields) {
    const value = params.get(field) ?? ''
    if (offered[field](value)) filter[field] = value
  }
  return Object.keys(filter).length ? filter : undefined
}

/** Adds a filter in a fixed order, so the same filter always makes the same address. */
export function writeFilter(params: URLSearchParams, filter?: CatalogFilter) {
  for (const field of filterFields) {
    const value = filter?.[field]
    if (value) params.set(field, value)
  }
}

/** Whether the filter leaves titles out. An order alone does not. */
export function narrows(filter?: CatalogFilter) {
  return filterFields.some(field => field !== 'sort' && filter?.[field])
}

/**
 * The filter a listing uses. Browsing lists the latest premieres first anyway,
 * so asking for that order only makes a different address for the same list.
 */
export function listingFilter(query: string, filter?: CatalogFilter): CatalogFilter | undefined {
  if (query.trim() || filter?.sort !== recentSort) return filter
  const rest = { ...filter }
  delete rest.sort
  return Object.keys(rest).length ? rest : undefined
}
