import { statusName } from '../catalog/card'
import { genreName, seasonName } from '../catalog/filters'
import { animePath } from '../catalog/identity'
import { getJSON } from '../shared/api'
import { creditLink, el } from '../shared/dom'
import { formatNumber, getLocale, t } from '../shared/i18n'

/** A genre by the key the interface translates, or by the source's own name. */
interface Genre {
  key?: string
  name: string
}

/** Another title. language is "en", "ja", "es", "synonyms" or the source's own label. */
interface AlternateTitle {
  language: string
  title: string
}

/** How a series was made and broadcast, as its publisher lists it. url is its page there. */
export interface SeriesInfo {
  genres?: Genre[]
  studios?: string[]
  season?: string
  year?: number
  demographic?: string
  episodes?: number
  /** The length of an episode. */
  minutes?: number
  premiere?: string
  status?: string
  score?: number
  titles?: AlternateTitle[]
  url?: string
}

export function getInfo(id: string, signal: AbortSignal) {
  return getJSON<SeriesInfo>(animePath(id) + '/informacion', signal)
}

const dateOptions = { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' } as const
const longDates = { es: new Intl.DateTimeFormat('es-ES', dateOptions), ca: new Intl.DateTimeFormat('ca-ES', dateOptions) }

const titleLanguages = new Map<string, [string, string]>([
  ['en', ['Título en inglés', 'Títol en anglès']],
  ['ja', ['Título en japonés', 'Títol en japonès']],
  ['es', ['Título en español', 'Títol en castellà']],
  ['synonyms', ['Otros títulos', 'Altres títols']],
])

/** The genres besides the demographic, which has a row of its own. */
function genres(info: SeriesInfo) {
  return (info.genres ?? []).filter(genre => !info.demographic || genre.key !== info.demographic)
    .map(genre => (genre.key && genreName(genre.key)) || genre.name).join(', ')
}

function broadcastSeason(info: SeriesInfo) {
  const season = info.season && (seasonName(info.season) ?? info.season)
  return [season, info.year].filter(Boolean).join(' ')
}

function length(minutes: number) {
  if (minutes < 60) return minutes + ' min'
  const rest = minutes % 60
  return Math.floor(minutes / 60) + ' h' + (rest ? ' ' + rest + ' min' : '')
}

function duration({ minutes, episodes }: SeriesInfo) {
  if (!minutes) return
  return episodes === 1 ? length(minutes) : length(minutes) + t(' por episodio', ' per episodi')
}

function premiere({ premiere: day }: SeriesInfo) {
  const date = new Date(day + 'T00:00:00Z')
  if (!day || !Number.isFinite(date.getTime())) return
  const time = el('time', '', longDates[getLocale()].format(date))
  time.dateTime = day
  return time
}

type Fact = (info: SeriesInfo) => [label: string, value: string | Node | undefined]

/** The rows of Detalles, in order. A row without a value is left out. */
const facts: Fact[] = [
  info => [t('Géneros', 'Gèneres'), genres(info)],
  ({ studios = [] }) => [studios.length > 1 ? t('Estudios', 'Estudis') : t('Estudio', 'Estudi'), studios.join(', ')],
  info => [t('Temporada', 'Temporada'), broadcastSeason(info)],
  ({ demographic }) => [t('Demografía', 'Demografia'), demographic && (genreName(demographic) ?? demographic)],
  ({ episodes }) => [t('Episodios', 'Episodis'), episodes ? formatNumber(episodes) : undefined],
  info => [t('Duración', 'Durada'), duration(info)],
  info => [t('Estreno', 'Estrena'), premiere(info)],
  ({ status }) => [t('Estado', 'Estat'), status && statusName(status)],
  ({ score }) => [t('Puntuación', 'Puntuació'), score ? formatNumber(score) + ' / 10' : undefined],
]

function titleRow(list: HTMLElement, { language, title }: AlternateTitle) {
  const names = titleLanguages.get(language)
  const value = el('dd', '', title)
  if (names && language !== 'synonyms') value.lang = language
  list.append(el('dt', '', names ? t(...names) : language), value)
}

/** Detalles: the publisher's facts and the other titles of the series. Says whether there are any. */
export function renderFacts(root: HTMLElement, info: SeriesInfo) {
  const list = el('dl', 'fact-list')
  for (const fact of facts) {
    const [label, value] = fact(info)
    if (!value) continue
    const item = el('dd')
    item.append(value)
    list.append(el('dt', '', label), item)
  }
  for (const title of info.titles ?? []) titleRow(list, title)
  if (!list.childElementCount) {
    root.replaceChildren()
    return false
  }
  const credit = el('p', 'source-credit')
  credit.append(t('Fuente: ', 'Font: '), creditLink('JKAnime', info.url ?? ''))
  root.replaceChildren(el('h3', 'info-title', t('Detalles', 'Detalls')), list, credit)
  return true
}
