import { EpisodeGroup, validEpisode } from '../playback/editions'
import { listingFilter, readFilter, writeFilter, type CatalogFilter } from './filters'
import { episodeNumber } from './identity'

export const Section = { Home: 'inicio', Library: 'mi-lista', Directory: 'catalogo', Schedule: 'horario', Settings: 'ajustes' } as const
export type Section = typeof Section[keyof typeof Section]
/** The pages besides the directory that open anime: Inicio, Mi lista and Horario. */
export type ListSection = typeof Section.Home | typeof Section.Library | typeof Section.Schedule
type PageSection = Exclude<Section, typeof Section.Directory>

const pageSections: ReadonlySet<string> = new Set([Section.Home, Section.Library, Section.Schedule, Section.Settings])

function isPageSection(section: string): section is PageSection {
  return pageSections.has(section)
}
export const WatchGroup = { ...EpisodeGroup, Published: 'indice' } as const
export type WatchGroup = typeof WatchGroup[keyof typeof WatchGroup]

export interface WatchTarget {
  number: string
  group: WatchGroup
}

export interface CatalogRoute {
  section?: PageSection
  query: string
  page: number
  id?: string
  watch?: WatchTarget
  /** The directory's filter, kept while an anime opened from it is shown. */
  filter?: CatalogFilter
}

function decodeAnimeID(value: string) {
  try {
    return decodeURIComponent(value)
  } catch {
    return ''
  }
}

function isWatchGroup(group: string): group is WatchGroup {
  return group === WatchGroup.Subtitled || group === WatchGroup.Dubbed || group === WatchGroup.Published
}

export function readRoute(hash: string): CatalogRoute {
  const [path, search] = hash.slice(1).split('?', 2)
  const params = new URLSearchParams(search)
  const section = path.slice(1)
  if (path.startsWith('/') && isPageSection(section)) {
    return { query: '', page: 1, section }
  }
  const page = Number(params.get('p'))
  let id: string | undefined
  let watch: WatchTarget | undefined
  if (path.startsWith('/anime/')) {
    const parts = path.slice('/anime/'.length).split('/')
    const [anime, view, number, group] = parts
    id = parts.length === 1 ? decodeAnimeID(anime) : ''
    if (parts.length === 4 && view === 'episodio' && validEpisode(number) && isWatchGroup(group)) {
      id = decodeAnimeID(anime)
      watch = { number: episodeNumber(id, number), group }
    }
  }
  const query = params.get('q') ?? ''
  return { query, page: Number.isSafeInteger(page) && page > 0 ? page : 1, id, watch, filter: listingFilter(query, readFilter(params)) }
}

export function routeHash({ query, page, id, watch, section, filter }: CatalogRoute) {
  if (section) return '#/' + section
  const params = new URLSearchParams()
  if (query) params.set('q', query)
  writeFilter(params, listingFilter(query, filter))
  if (page > 1) params.set('p', String(page))
  let path = id === undefined ? '/' + Section.Directory : '/anime/' + encodeURIComponent(id)
  if (id !== undefined && watch) path += '/episodio/' + watch.number + '/' + watch.group
  const search = params.toString()
  return '#' + path + (search ? '?' + search : '')
}
