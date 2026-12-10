import '../../styles/library.css'
import { button, el } from '../shared/dom'
import { t } from '../shared/i18n'
import { readLibrary, type LibraryEntry } from './api'

/** Followed series by their JKAnime slug, the name the schedule lists use. */
export type FollowedSeries = ReadonlyMap<string, LibraryEntry>

export function followedBySlug(entries: readonly LibraryEntry[] = []): FollowedSeries {
  return new Map(entries.filter(entry => entry.following && entry.slug).map(entry => [entry.slug, entry]))
}

/** Reads the followed series; without the library the lists simply show no marks. */
export async function readFollowed(signal: AbortSignal) {
  return followedBySlug(await readLibrary(signal).catch(() => undefined))
}

/** Whether a published episode comes after the last one watched. */
export function isNewEpisode(entry: LibraryEntry, episode?: string) {
  return episode !== undefined && entry.watched !== undefined && Number(episode) > Number(entry.watched)
}

/** Badges for a series card in the schedule lists. */
export function followMarks(followed: FollowedSeries, slug: string, episode?: string) {
  const entry = followed.get(slug)
  if (!entry) return
  const marks = el('span', 'follow-marks')
  marks.append(el('span', 'follow-mark', t('Siguiendo', 'Seguint')))
  if (isNewEpisode(entry, episode)) marks.append(el('span', 'follow-mark is-new', t('Nuevo', 'Nou')))
  return marks
}

/** A toggle that narrows a schedule list to the followed series. */
export function mineToggle(pressed: boolean, change: (pressed: boolean) => void) {
  const toggle = button(t('Mis series', 'Les meves sèries'), () => {
    const next = toggle.getAttribute('aria-pressed') !== 'true'
    toggle.setAttribute('aria-pressed', String(next))
    change(next)
  }, 'schedule-option mine-toggle')
  toggle.setAttribute('aria-pressed', String(pressed))
  return toggle
}
