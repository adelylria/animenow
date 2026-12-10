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

function entryLink(entry: ScheduleEntry, weekly: boolean, followed: FollowedSeries) {
  const link = el('a', 'schedule-card poster-card')
  const number = !weekly && entry.episode && validEpisode(entry.episode) ? entry.episode : undefined
  link.href = routeHash({ id: 'jk:' + entry.slug, query: '', page: 1,
    watch: number ? { number, group: WatchGroup.Published } : undefined })
  link.dataset.nav = ''
  link.dataset.id = [entry.slug, entry.episode].join('/')
  const frame = poster(entry.cover)
  frame.classList.add('schedule-poster')
  const marks = followMarks(followed, entry.slug, entry.episode)
  if (marks) frame.append(marks)
  if (entry.episode) {
    const episode = el('span', 'schedule-episode', (weekly ? t('Último ep. ', 'Últim ep. ') : 'Ep. ') + entry.episode)
    frame.append(episode)
  }
  link.append(frame, el('strong', 'schedule-name poster-title', entry.title))
  if (entry.dateLabel || !weekly) link.append(el('span', 'schedule-date poster-meta', entry.dateLabel || t('Sin fecha publicada', 'Sense data publicada')))
  link.title = number
    ? t('Ver «', 'Mira «') + entry.title + t('», episodio ', '», episodi ') + number
    : t('Ver la ficha de «', 'Consulta la fitxa de «') + entry.title + '»'
  return link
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
