import { routeHash, WatchGroup } from '../catalog/routes'
import { followMarks, type FollowedSeries } from '../library/followed'
import { validEpisode } from '../playback/editions'
import { el } from '../shared/dom'
import { poster } from '../shared/poster'
import { t } from '../shared/i18n'

export interface ScheduleEntry {
  title: string
  slug: string
  cover?: string
  episode?: string
  dateLabel?: string
}

/** What a series card shows: its poster with a label on it, its name and a line below. */
export interface SeriesCard {
  slug: string
  title: string
  cover?: string
  /** The published episode the card opens. Without one it opens the series. */
  watch?: string
  /** The episode the follow marks compare with the last one watched. */
  episode?: string
  badge?: string
  meta?: string
  /** Names the card, so the focus can return to it. */
  id: string
}

/** A poster card that opens a JKAnime series, or one of its episodes. Its classes start with its kind. */
export function seriesCard(card: SeriesCard, followed: FollowedSeries, kind: 'schedule' | 'popular') {
  const link = el('a', kind + '-card poster-card')
  link.href = routeHash({ id: 'jk:' + card.slug, query: '', page: 1,
    watch: card.watch ? { number: card.watch, group: WatchGroup.Published } : undefined })
  link.dataset.nav = ''
  link.dataset.id = card.id
  const frame = poster(card.cover)
  frame.classList.add(kind + '-poster')
  const marks = followMarks(followed, card.slug, card.episode)
  if (marks) frame.append(marks)
  if (card.badge) frame.append(el('span', kind + '-badge', card.badge))
  link.append(frame, el('strong', kind + '-name poster-title', card.title))
  if (card.meta) link.append(el('span', kind + '-meta poster-meta', card.meta))
  link.title = card.watch
    ? t('Ver «', 'Mira «') + card.title + t('», episodio ', '», episodi ') + card.watch
    : t('Ver la ficha de «', 'Consulta la fitxa de «') + card.title + '»'
  return link
}

function entryLink(entry: ScheduleEntry, weekly: boolean, followed: FollowedSeries) {
  const episodeLabel = weekly ? t('Último ep. ', 'Últim ep. ') : 'Ep. '
  const undated = weekly ? undefined : t('Sin fecha publicada', 'Sense data publicada')
  return seriesCard({
    slug: entry.slug, title: entry.title, cover: entry.cover, episode: entry.episode,
    watch: !weekly && entry.episode && validEpisode(entry.episode) ? entry.episode : undefined,
    badge: entry.episode ? episodeLabel + entry.episode : undefined,
    meta: entry.dateLabel || undated,
    id: [entry.slug, entry.episode].join('/'),
  }, followed, 'schedule')
}

export function entryList(entries: ScheduleEntry[], followed: FollowedSeries, weekly = false) {
  const list = el('ul', 'schedule-list poster-grid')
  for (const entry of entries) {
    const item = el('li')
    item.append(entryLink(entry, weekly, followed))
    list.append(item)
  }
  return list
}

/** The entries of the series the viewer follows. */
export function onlyFollowed<T extends ScheduleEntry>(entries: T[], followed: FollowedSeries) {
  return entries.filter(entry => followed.has(entry.slug))
}
