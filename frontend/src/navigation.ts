import { animeViews } from './catalog/anime-view'
import { catalogDirectory } from './catalog/directory'
import { isJKAnimeID } from './catalog/identity'
import { readRoute, routeHash, Section, type CatalogRoute, type ListSection } from './catalog/routes'
import { mountLibraryView } from './library/view'
import { mountHome, mountTimetable } from './schedule/views'
import { renderSettings } from './settings/view'
import { byID } from './shared/dom'
import { t } from './shared/i18n'

interface ListPage {
  root: string
  title: () => string
  back: () => string
  mount: (root: HTMLElement, signal: AbortSignal) => Promise<void>
}

/** The pages besides the directory that open anime, and the way back to each one. */
const listPages: Record<ListSection, ListPage> = {
  [Section.Home]: { root: 'home', title: () => t('Inicio', 'Inici'), back: () => t('Volver a Inicio', "Torna a l'inici"), mount: mountHome },
  [Section.Library]: { root: 'library', title: () => t('Mi lista', 'La meva llista'), back: () => t('Volver a Mi lista', 'Torna a la meva llista'), mount: mountLibraryView },
  [Section.Schedule]: { root: 'timetable', title: () => t('Horario semanal', 'Horari setmanal'), back: () => t('Volver a Horario', "Torna a l'horari"), mount: mountTimetable },
}

function isListSection(section: unknown): section is ListSection {
  return typeof section === 'string' && Object.hasOwn(listPages, section)
}

function saveReturnPosition(link: HTMLAnchorElement) {
  const episodeLink = link.closest('#episode-index')
  // The way back puts these links where they were, whatever loads above them.
  const placed = link.closest('#episode-index, #info-related')
  const bounds = link.getBoundingClientRect()
  history.replaceState({
    ...history.state, scroll: scrollY, focusID: link.dataset.id,
    focusEpisode: episodeLink ? link.hash : undefined,
    focusLatest: episodeLink ? link.matches('.index-latest') : undefined,
    focusTop: placed && bounds.bottom > 0 && bounds.top < innerHeight ? bounds.top : undefined,
    viewWidth: innerWidth, viewHeight: innerHeight,
  }, '')
}

function followLink(link: HTMLAnchorElement, navigate: () => void) {
  if (link.id === 'back-to-catalog' || link.id === 'back-to-detail') {
    if (history.state?.returnHash === link.hash) history.back()
    else {
      history.replaceState(null, '', link.hash)
      navigate()
    }
    return
  }
  if (link.hash === location.hash) return
  // Moving between episodes keeps the way back to where the viewer came from.
  if (link.closest('.watch-sidebar') || link.dataset.replace !== undefined) {
    history.replaceState(history.state, '', link.hash)
  } else {
    const returnHash = location.hash
    saveReturnPosition(link)
    const section = activeSection(readRoute(returnHash))
    history.pushState({ returnHash, listOrigin: readRoute(link.hash).id === undefined ? undefined : section }, '', link.hash)
  }
  navigate()
}

// An anime belongs to the section it was opened from. Inicio, Mi lista and
// Horario open any series; only the directory lists none of JKAnime's own.
function activeSection(route: CatalogRoute): Section {
  if (route.section) return route.section
  const origin = history.state?.listOrigin
  if (isListSection(origin)) return origin
  if (!isJKAnimeID(route.id)) return Section.Directory
  return route.watch ? Section.Home : Section.Schedule
}

function setBackLink(id: string, href: string, label: string) {
  const link = byID<HTMLAnchorElement>(id)
  link.href = href
  link.lastElementChild!.textContent = label
}

function updateAnimeLinks(route: CatalogRoute, section: Section) {
  const detail = routeHash({ ...route, watch: undefined })
  const source = history.state?.returnHash ?? ''
  const previous = readRoute(source)
  const list = isListSection(section) ? listPages[section] : undefined
  // An episode opened straight from a list goes back to that list.
  const listEpisode = list && previous.section === section && route.watch ? list : undefined
  setBackLink('back-to-detail', listEpisode ? source : detail, listEpisode ? listEpisode.back() : t('Volver a la ficha', 'Torna a la fitxa'))
  const extra = byID<HTMLAnchorElement>('watch-detail-link')
  extra.hidden = !listEpisode
  extra.href = detail
  if (!list) {
    setBackLink('back-to-catalog', routeHash({ ...route, id: undefined, watch: undefined }), t('Volver al catálogo', 'Torna al catàleg'))
  } else if (previous.id === route.id && previous.watch) {
    setBackLink('back-to-catalog', source, t('Volver al episodio', "Torna a l'episodi"))
  } else {
    setBackLink('back-to-catalog', '#/' + section, list.back())
  }
}

function displayRoute(route: CatalogRoute) {
  for (const [section, page] of Object.entries(listPages)) byID(page.root).hidden = route.section !== section
  byID('settings').hidden = route.section !== Section.Settings
  byID('directory').hidden = !!route.section || route.id !== undefined
  byID('detail').hidden = route.id === undefined || !!route.watch
  byID('watch').hidden = !route.watch
  const section = activeSection(route)
  if (route.id !== undefined) updateAnimeLinks(route, section)
  for (const link of document.querySelectorAll<HTMLAnchorElement>('.primary-links a')) {
    if (link.hash === '#/' + section) link.setAttribute('aria-current', route.id ? 'location' : 'page')
    else link.removeAttribute('aria-current')
  }
}

async function openList(section: ListSection, signal: AbortSignal, restore: boolean) {
  const page = listPages[section]
  const root = byID(page.root)
  document.title = page.title() + ' · animenow'
  await page.mount(root, signal)
  if (!restore || signal.aborted) return
  const link = [...root.querySelectorAll<HTMLAnchorElement>('a[data-id]')]
    .find(anchor => anchor.dataset.id === history.state?.focusID)
  const target = link ?? root.querySelector('h1')
  target?.focus({ preventScroll: true })
  scrollTo(0, history.state?.scroll ?? 0)
}

function openSettings(restore: boolean, signal: AbortSignal) {
  document.title = t('Ajustes', 'Configuració') + ' · animenow'
  renderSettings(byID('settings'), signal)
  if (restore) {
    byID('settings-title').focus({ preventScroll: true })
    scrollTo(0, history.state?.scroll ?? 0)
  }
}

export function mountApp(onFirstView?: (signal: AbortSignal) => Promise<void>) {
  let active: AbortController
  const directory = catalogDirectory(navigate, () => active.abort())
  const anime = animeViews(directory.find, navigate)
  history.scrollRestoration = 'manual'

  async function navigate(restore = true) {
    directory.cancelTyping()
    active?.abort()
    active = new AbortController()
    const { signal } = active
    const route = readRoute(location.hash)
    displayRoute(route)
    if (restore && !history.state?.scroll) scrollTo(0, 0)
    if (route.id === undefined) {
      anime.leave()
      if (isListSection(route.section)) await openList(route.section, signal, restore)
      else if (route.section === Section.Settings) openSettings(restore, signal)
      else await directory.show(route, signal, restore)
    } else {
      await anime.show(route, route.id, signal, restore)
    }
    if (onFirstView && !signal.aborted) {
      await onFirstView(signal)
      if (!signal.aborted) onFirstView = undefined
    }
  }

  document.addEventListener('click', event => {
    if (event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
    if (!(event.target instanceof Element)) return
    const link = event.target.closest<HTMLAnchorElement>('a[data-nav]')
    if (!link) return
    event.preventDefault()
    followLink(link, navigate)
  })
  globalThis.addEventListener('hashchange', () => void navigate())
  if (!location.hash) history.replaceState(null, '', '#/' + Section.Home)
  void navigate(Boolean(history.state?.focusID || history.state?.scroll))

  return async () => {
    const scroll = scrollY
    anime.leave()
    const rendering = navigate(false)
    const { signal } = active
    await rendering
    if (!signal.aborted) scrollTo(0, scroll)
  }
}
