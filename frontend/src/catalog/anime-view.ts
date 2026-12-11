import { relatedLink } from '../details/related'
import { mountDetails, resetDetails } from '../details/view'
import { mountGuides } from '../episodes/guides'
import { mountFollow } from '../library/follow'
import { seriesContext, type SeriesContext } from '../library/series'
import { episodeIndexSource } from '../playback/episode-index'
import { mountEpisodeIndex } from '../playback/index-view'
import { mountIndexedWatch } from '../playback/indexed-watch'
import { mountNextEpisode } from '../playback/next-episode'
import { episodeViewing } from '../playback/viewing'
import type { PlayerPreference } from '../playback/watch'
import { byID, button } from '../shared/dom'
import { t } from '../shared/i18n'
import { getAnime, type Anime } from './catalog'
import { isJKAnimeID, isThreeCatID } from './identity'
import { mountIntroduction } from './introduction'
import { readRoute, routeHash, WatchGroup, type CatalogRoute, type WatchTarget } from './routes'
import { renderDetail, renderSpanishSynopsis } from './views'

interface OpenAnime {
  id: string
  lifetime: AbortController
  data: Promise<Anime>
  series: SeriesContext
  published: ReturnType<typeof episodeIndexSource>
  detailReady?: Promise<void>
  /** Información, once its parts have loaded or failed. */
  detailsReady?: Promise<void>
  preference: PlayerPreference
}

function openAnime(id: string, card: Anime | undefined): OpenAnime {
  const lifetime = new AbortController()
  const data = card ? Promise.resolve(card) : getAnime(id, lifetime.signal)
  const series = seriesContext(id, data)
  return { id, lifetime, data, series, published: episodeIndexSource(id, lifetime.signal, series), preference: {} }
}

function renderAnimePage(state: OpenAnime, anime: Anime, detailRoute: CatalogRoute, watch: WatchTarget | undefined,
  signal: AbortSignal, initialEpisode?: string) {
  const { id, lifetime } = state
  const href = (number: string) => routeHash({ ...detailRoute, watch: { number, group: watch?.group ?? WatchGroup.Published } })
  const indexOptions = { ...state.published, href }
  if (!watch) {
    document.title = anime.title + ' · animenow'
    if (state.detailReady) return
    renderDetail(anime)
    byID('episode-index').hidden = false
    const fromKitsu = /^[1-9]\d*$/.test(id)
    if (fromKitsu) {
      mountIntroduction(id, lifetime.signal)
      mountGuides(id, lifetime.signal)
    }
    state.detailReady = mountEpisodeIndex(byID('episode-index'), {
      ...indexOptions, initialEpisode, onSynopsis: fromKitsu ? renderSpanishSynopsis : undefined,
      onSeries: series => void mountFollow(byID('detail-follow'), state.series, series, lifetime.signal),
    }, lifetime.signal).ready
    // 3Cat's programs have no publisher page and no related entries.
    if (!isThreeCatID(id)) {
      const fichaHref = (other: string) => routeHash({ ...detailRoute, id: other })
      state.detailsReady = mountDetails(id, { format: anime.format, href: fichaHref }, lifetime.signal)
    }
    return
  }
  const index = mountEpisodeIndex(byID('watch-index'), { ...indexOptions, compact: true, current: watch.number }, signal)
  const countDown = mountNextEpisode(id, watch.number, href, signal)
  const viewing = episodeViewing(index, state.series, watch.number, countDown)
  const requestedGroup = watch.group === WatchGroup.Published ? undefined : watch.group
  mountIndexedWatch(anime, watch.number, signal, state.preference, viewing, requestedGroup)
}

/** The link the viewer left the ficha from: an episode or a related entry. */
function linkToRestore(state: Record<string, unknown> | null) {
  if (typeof state?.focusEpisode === 'string') {
    return [...document.querySelectorAll<HTMLAnchorElement>('#episode-index a')]
      .find(link => link.hash === state.focusEpisode &&
        (state.focusLatest === undefined || state.focusLatest === link.matches('.index-latest')))
  }
  return typeof state?.focusID === 'string' ? relatedLink(state.focusID) : undefined
}

/** What the way back to the ficha waits for, so it can focus the link the viewer left from. */
function linkReady(state: OpenAnime, onDetail: boolean, initialEpisode?: string) {
  if (initialEpisode) return state.detailReady
  if (onDetail && typeof history.state?.focusID === 'string') return Promise.all([state.detailReady, state.detailsReady])
}

function restoreAnimeFocus(heading: HTMLElement, onDetail: boolean) {
  const state = history.state
  const link = onDetail ? linkToRestore(state) : undefined
  const target = link ?? heading
  target.focus({ preventScroll: true })
  scrollTo(0, state?.scroll ?? 0)
  if (!link) return
  if (state.viewWidth !== innerWidth || state.viewHeight !== innerHeight) {
    link.scrollIntoView({ block: 'nearest' })
  } else if (typeof state.focusTop === 'number') {
    // Other sources can add sections above the link while the viewer is away.
    scrollBy(0, link.getBoundingClientRect().top - state.focusTop)
  }
}

function episodeToRestore(restore: boolean, watch?: WatchTarget) {
  const hash = history.state?.focusEpisode
  if (!restore || watch || typeof hash !== 'string') return
  return readRoute(hash).watch?.number
}

function prepareAnimeView(watch?: WatchTarget) {
  const heading = byID(watch ? 'watch-title' : 'anime-title')
  const status = byID(watch ? 'watch-message' : 'detail-status')
  if (watch) {
    byID('watch-next').hidden = true
    byID('watch-anime').textContent = ''
    byID('watch-episode-title').textContent = ''
    byID('watch-group').textContent = ''
    byID('watch-index').replaceChildren()
    byID('watch-versions').replaceChildren()
    byID('watch-versions').hidden = true
    byID('watch-index-status').hidden = true
    byID('watch-options').replaceChildren()
    byID('watch-idle').querySelector('img')?.remove()
    byID('playback-feedback').textContent = ''
    heading.textContent = t('Episodio ', 'Episodi ') + watch.number
    status.textContent = t('Cargando el episodio…', 'S’està carregant l’episodi…')
  }
  return { heading, status }
}

export function animeViews(fromCatalog: (id: string) => Anime | undefined, retry: () => void) {
  let current: OpenAnime | undefined

  function leave() {
    current?.lifetime.abort()
    current = undefined
  }

  async function show(route: CatalogRoute, id: string, signal: AbortSignal, restore: boolean) {
    const watch = route.watch
    const detailRoute = { ...route, watch: undefined }
    const fresh = current?.id !== id
    if (fresh) {
      leave()
      byID('episode-index').replaceChildren()
      byID('episode-index').hidden = true
      byID('detail-status').hidden = true
      byID('detail-follow').replaceChildren()
      byID('detail-follow').hidden = true
      resetDetails()
      const guides = byID<HTMLDetailsElement>('episodes')
      guides.hidden = true
      guides.open = false
      byID('intro-es').hidden = true
      renderDetail(undefined)
    }
    const { heading, status } = prepareAnimeView(watch)
    if (!/^[1-9]\d*$/.test(id) && !isJKAnimeID(id) && !isThreeCatID(id)) {
      heading.textContent = t('Ficha no encontrada', 'No s’ha trobat la fitxa')
      document.title = heading.textContent + ' · animenow'
      status.textContent = ''
      if (restore) restoreAnimeFocus(heading, false)
      return
    }
    try {
      current ??= openAnime(id, fromCatalog(id))
      const state = current
      const anime = await state.data
      if (signal.aborted) return
      const initialEpisode = episodeToRestore(restore, watch)
      renderAnimePage(state, anime, detailRoute, watch, signal, initialEpisode)
      await linkReady(state, restore && !watch, initialEpisode)
    } catch {
      if (signal.aborted) return
      leave()
      document.title = t('Ficha no disponible', 'Fitxa no disponible') + ' · animenow'
      heading.textContent = t('No se pudo cargar la ficha.', 'No s’ha pogut carregar la fitxa.')
      status.replaceChildren(button(t('Reintentar', 'Torna-ho a provar'), retry))
      status.hidden = false
    }
    if (restore && !signal.aborted) restoreAnimeFocus(heading, !watch)
  }
  return { show, leave }
}
