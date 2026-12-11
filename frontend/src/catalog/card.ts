import { el } from '../shared/dom'
import { poster } from '../shared/poster'
import { formatNumber, getLocale, t } from '../shared/i18n'
import { formatAndYear, formatType, type Anime } from './catalog'
import { routeHash, type CatalogRoute } from './routes'

export const PublishedStatus = { Complete: 'complete', Unknown: 'unknown' } as const

export interface PublishedCount {
  count: number
  status: typeof PublishedStatus[keyof typeof PublishedStatus]
  /** A remembered count that is due to be read again. */
  stale?: boolean
}

const dateOptions = { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' } as const
const premiereDates = { es: new Intl.DateTimeFormat('es-ES', dateOptions), ca: new Intl.DateTimeFormat('ca-ES', dateOptions) }
const statuses = new Map<string, [string, string]>([
  ['current', ['En emisión', 'En emissió']], ['finished', ['Finalizado', 'Acabat']], ['upcoming', ['Próximamente', 'Pròximament']],
  ['unreleased', ['Sin estrenar', 'Sense estrenar']], ['tba', ['Por anunciar', 'Per anunciar']],
])

/** The airing status of a series in the interface language, when it is known. */
export function statusName(status: string) {
  const pair = statuses.get(status)
  return pair ? t(...pair) : undefined
}

function cardMetadata(anime: Anime) {
  const meta = el('span', 'anime-format poster-meta', formatAndYear(anime))
  const date = new Date(anime.startDate + 'T00:00:00Z')
  if (Number.isFinite(date.getTime())) {
    const time = el('time', '', premiereDates[getLocale()].format(date))
    time.dateTime = anime.startDate
    const format = formatType(anime)
    meta.replaceChildren(format ? format + ' · ' : '', time)
  }
  return meta
}

function episodeLabel(value?: PublishedCount) {
  if (!value) return t('Consultando episodios', 'S’estan consultant els episodis')
  if (value.status === PublishedStatus.Unknown) return t('Total publicado sin confirmar', 'Total publicat per confirmar')
  if (value.count === 0) return t('Sin episodios publicados', 'Sense episodis publicats')
  const unit = value.count === 1 ? t(' episodio publicado', ' episodi publicat') : t(' episodios publicados', ' episodis publicats')
  return formatNumber(value.count) + unit
}

function episodeNumber(value?: PublishedCount) {
  if (!value) return '…'
  return value.status === PublishedStatus.Unknown ? '?' : String(value.count)
}

export function catalogCard(anime: Anime, route: CatalogRoute, index: number) {
  const item = el('li', 'catalog-card')
  const anchor = el('a', 'anime-card poster-card')
  anchor.href = routeHash({ ...route, id: anime.id })
  anchor.dataset.nav = ''
  anchor.title = anime.title
  anchor.dataset.id = anime.id
  const cover = poster(anime.cover, '', index < 6 ? 'eager' : 'lazy')
  const stateLabel = statusName(anime.status ?? '')
  if (stateLabel) {
    const state = el('span', 'anime-status', stateLabel)
    state.dataset.status = anime.status
    cover.append(state)
  }
  const metadata = cardMetadata(anime)
  anchor.append(cover, el('span', 'anime-name poster-title', anime.title))
  if (metadata.textContent) anchor.append(metadata)

  const badge = el('span', 'anime-episode-count')
  badge.setAttribute('aria-hidden', 'true')
  const number = el('span', 'anime-episode-number')
  badge.append(number, el('span', 'anime-episode-unit', 'EP.'))
  cover.append(badge)
  item.append(anchor)

  function display(value?: PublishedCount) {
    const label = episodeLabel(value)
    number.textContent = episodeNumber(value)
    badge.title = label
    badge.toggleAttribute('data-empty', value?.status === PublishedStatus.Complete && value.count === 0)
    anchor.setAttribute('aria-label', [anime.title, metadata.textContent, stateLabel, label].filter(Boolean).join(' · '))
  }
  display()
  return { id: anime.id, item, display }
}

export type CatalogCard = ReturnType<typeof catalogCard>
