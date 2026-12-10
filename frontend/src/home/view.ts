import { readLibrary } from '../library/api'
import { followedBySlug } from '../library/followed'
import { mountLibrary } from '../library/home'
import { createView, mountLatestEpisodes, timetableShortcut } from '../schedule/views'
import { el } from '../shared/dom'
import { t } from '../shared/i18n'

/** Inicio: what the viewer is watching and following, then the latest episodes. */
export async function mountHome(root: HTMLElement, signal: AbortSignal) {
  const { header, body } = createView(root, t('Inicio', 'Inici'), 'home-title')
  header.append(timetableShortcut())
  const library = el('div', 'home-library')
  const latest = el('section', 'home-section')
  body.append(library, latest)
  // One read of the library serves both parts of the page.
  const entries = readLibrary(signal).catch(() => undefined)
  await Promise.all([
    entries.then(list => {
      if (!signal.aborted) mountLibrary(library, list, signal)
    }),
    mountLatestEpisodes(latest, entries.then(followedBySlug), signal),
  ])
}
