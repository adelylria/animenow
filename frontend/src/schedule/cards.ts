import { routeHash, WatchGroup } from '../catalog/routes'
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

function entryLink(entry: ScheduleEntry, weekly: boolean) {
  const link = el('a', 'schedule-card poster-card')
  const number = !weekly && entry.episode && validEpisode(entry.episode) ? entry.episode : undefined
  link.href = routeHash({ id: 'jk:' + entry.slug, query: '', page: 1,
    watch: number ? { number, group: WatchGroup.Published } : undefined })
  link.dataset.nav = ''
  link.dataset.id = [entry.slug, entry.episode].join('/')
  const frame = poster(entry.cover)
  frame.classList.add('schedule-poster')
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

export function entryList(entries: ScheduleEntry[], weekly = false) {
  const list = el('ul', 'schedule-list poster-grid')
  for (const entry of entries) {
    const item = el('li')
    item.append(entryLink(entry, weekly))
    list.append(item)
  }
  return list
}
