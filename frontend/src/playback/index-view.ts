import { formatNumber, t } from '../shared/i18n'
import '../../styles/episode-index.css'
import type { Synopsis } from '../catalog/catalog'
import { button, el, revealListItem } from '../shared/dom'
import { validEpisode } from './editions'
import type { episodeIndexSource, EpisodeIndexEntry, EpisodeIndexPage } from './episode-index'
import { mountWatchedControls } from './watched-controls'

type IndexOptions = ReturnType<typeof episodeIndexSource> & {
  href(number: string): string
  current?: string
  initialEpisode?: string
  compact?: boolean
  onSynopsis?: (synopsis: Synopsis) => void
  /** Called once the publisher's series is known, so it can join the library. */
  onSeries?: (publisherId: string) => void
}

function episodeRow(entry: EpisodeIndexEntry, options: IndexOptions, match?: string,
  watchedControl?: (number: string, label: string) => HTMLButtonElement) {
  const tile = el('a', 'index-card')
  tile.dataset.nav = ''
  tile.dataset.episode = entry.number
  tile.href = options.href(entry.number)
  if (entry.number === options.current) tile.setAttribute('aria-current', 'page')
  if (entry.number === match) tile.dataset.match = ''
  const label = t('Capítulo ', 'Capítol ') + entry.number
  const title = entry.title?.trim()
  tile.setAttribute('aria-label', title ? label + ' · ' + title : label)
  const picture = el('span', 'index-image')
  picture.setAttribute('aria-hidden', 'true')
  picture.append(el('span', 'index-image-fallback', t('Sin miniatura', 'Sense miniatura')))
  if (entry.thumbnail) {
    const image = el('img')
    image.alt = ''
    image.loading = 'lazy'
    image.decoding = 'async'
    image.addEventListener('error', () => image.remove(), { once: true })
    image.src = entry.thumbnail
    picture.append(image)
  }
  tile.append(picture)
  if (!watchedControl) tile.append(el('span', 'index-number', label))
  if (title) tile.append(el('span', 'index-episode-title', title))
  const row = el('li')
  row.append(tile)
  if (watchedControl) row.append(watchedControl(entry.number, label))
  return row
}

export function mountEpisodeIndex(parent: HTMLElement, options: IndexOptions, lifetime: AbortSignal) {
  const section = el('section', options.compact ? 'episode-browser is-compact' : 'episode-browser')
  section.setAttribute('aria-label', t('Índice de capítulos', 'Índex de capítols'))
  const header = el('div', 'index-heading')
  const heading = el('h2', '', t('Capítulos publicados', 'Capítols publicats'))
  const count = el('p', 'index-count')
  header.append(heading, count)
  const note = el('p', 'index-note', t('Al abrir un capítulo se comprueban sus idiomas y reproductores disponibles.', 'Quan obris un capítol es comproven els idiomes i reproductors disponibles.'))
  if (options.compact) section.append(count)
  else section.append(header, note)

  const tools = el('div', 'index-tools')
  const range = el('select', 'index-range')
  range.setAttribute('aria-label', t('Rango de capítulos', 'Interval de capítols'))
  const search = el('form', 'index-search')
  search.setAttribute('role', 'search')
  search.setAttribute('aria-label', t('Buscar un capítulo por número', 'Cerca un capítol pel número'))
  const input = el('input')
  input.type = 'search'
  input.inputMode = 'decimal'
  input.autocomplete = 'off'
  input.maxLength = 12
  input.placeholder = t('N.º de capítulo', 'Núm. de capítol')
  input.setAttribute('aria-label', t('Número de capítulo', 'Número de capítol'))
  const submit = el('button', '', t('Buscar', 'Cerca'))
  submit.type = 'submit'
  search.append(input, submit)
  const reverse = button(t('Invertir orden', 'Inverteix l’ordre'), () => {
    if (!data) return
    descending = !descending
    void showPage(descending ? data.pages : 1)
  }, 'index-reverse')
  reverse.setAttribute('aria-pressed', 'false')
  tools.append(range, search, reverse)

  const latest = el('a', 'index-latest')
  latest.dataset.nav = ''
  const status = el('div', 'index-status')
  status.setAttribute('role', 'status')
  const historyStatus = el('div', 'index-history-status')
  historyStatus.setAttribute('role', 'status')
  const watched = mountWatchedControls(options.history, historyStatus, lifetime)
  const grid = el('ul', 'index-grid')
  grid.setAttribute('aria-label', t('Capítulos publicados', 'Capítols publicats'))
  tools.hidden = true
  latest.hidden = true
  section.append(tools, latest, status, historyStatus, grid)
  parent.replaceChildren(section)

  let data: EpisodeIndexPage | undefined
  let currentSeries: string | undefined
  let announcedSeries: string | undefined
  const rangeLabels = new Map<number, string>()
  let descending = false
  let active: AbortController | undefined
  lifetime.addEventListener('abort', () => active?.abort(), { once: true })

  function renderRanges(page: EpisodeIndexPage) {
    range.replaceChildren()
    if (page.page && page.episodes.length) {
      const first = page.episodes[0].number
      const last = page.episodes.at(-1)!.number
      rangeLabels.set(page.page, first === last ? 'Ep. ' + first : 'Ep. ' + first + ' – ' + last)
    }
    if (!page.page && page.episodes.length) range.add(new Option(t('Capítulo ', 'Capítol ') + page.episodes[0].number, '0'))
    for (let i = 0; i < page.pages; i++) {
      const n = descending ? page.pages - i : i + 1
      const first = (n - 1) * page.pageSize + 1
      const last = Math.min(n * page.pageSize, page.total)
      range.add(new Option(rangeLabels.get(n) ?? (t('Entradas ', 'Entrades ') + first + ' – ' + last), String(n)))
    }
    range.value = String(page.page)
  }

  function render(page: EpisodeIndexPage, match?: string) {
    if (!data && page.synopsis) options.onSynopsis?.(page.synopsis)
    data = page
    section.hidden = !page.total
    if (section.hidden) return
    count.textContent = formatNumber(page.total) + (page.total === 1 ? t(' capítulo publicado', ' capítol publicat') : t(' capítulos publicados', ' capítols publicats'))
    tools.hidden = !page.total
    latest.hidden = !page.latest
    if (page.latest) {
      latest.textContent = t('Último capítulo · ', 'Últim capítol · ') + page.latest
      latest.dataset.episode = page.latest
      latest.href = options.href(page.latest)
    }
    reverse.setAttribute('aria-pressed', String(descending))
    renderRanges(page)
    const historyPage = watched.show(page.publisherId)
    const rows = descending ? [...page.episodes].reverse() : page.episodes
    if (historyPage && rows.some(entry => entry.number === options.current)) currentSeries = page.publisherId
    if (historyPage && page.publisherId && page.publisherId !== announcedSeries) {
      announcedSeries = page.publisherId
      options.onSeries?.(page.publisherId)
    }
    grid.replaceChildren(...rows.map(entry => episodeRow(entry, options, match, historyPage?.control)))
    historyPage?.load()
    grid.scrollTop = 0
    status.textContent = rows.length ? '' : t('Este rango no contiene capítulos publicados.', 'Aquest interval no conté capítols publicats.')
  }

  async function request(task: (signal: AbortSignal) => Promise<void>, retry: () => void) {
    if (lifetime.aborted) return
    active?.abort()
    const controller = new AbortController()
    active = controller
    grid.setAttribute('aria-busy', 'true')
    status.textContent = t('Cargando capítulos…', 'S’estan carregant els capítols…')
    try {
      await task(controller.signal)
    } catch {
      if (controller.signal.aborted) return
      status.replaceChildren(t('No se pudieron cargar los capítulos. ', 'No s’han pogut carregar els capítols. '), button(t('Reintentar', 'Torna-ho a provar'), retry, 'index-retry'))
      if (data) range.value = String(data.page)
    } finally {
      if (!controller.signal.aborted) grid.setAttribute('aria-busy', 'false')
    }
  }

  function showPage(n: number) {
    input.value = ''
    return request(async signal => {
      const page = data?.page === n ? data : await options.loadPage(n, signal)
      if (!signal.aborted) render(page)
    }, () => void showPage(n))
  }

  function showEpisode(number: string, focus: boolean) {
    return request(async signal => {
      const { page, matched } = await options.findEpisodePage(number, data, signal)
      if (signal.aborted) return
      if (!matched) {
        if (!data) render(page)
        status.textContent = t('El capítulo ', 'El capítol ') + number + t(' no figura en el índice.', ' no figura a l’índex.')
        return
      }
      render(page, number)
      const result = grid.querySelector<HTMLElement>('[data-match]')
      if (!result) return
      if (focus) {
        result.focus({ preventScroll: true })
        result.scrollIntoView({ block: 'nearest', inline: 'nearest' })
      } else if (options.compact) revealListItem(grid, result)
    }, () => void showEpisode(number, focus))
  }

  range.addEventListener('change', () => void showPage(Number(range.value)))
  search.addEventListener('submit', event => {
    event.preventDefault()
    const number = input.value.trim().replace(',', '.').replace(/^0+(?=\d)/, '')
    if (!validEpisode(number)) {
      status.textContent = t('Introduce un número de capítulo válido.', 'Introdueix un número de capítol vàlid.')
      input.focus()
      return
    }
    void showEpisode(options.normalizeNumber(number), true)
  })
  const firstEpisode = options.current ?? options.initialEpisode
  const ready = firstEpisode ? showEpisode(firstEpisode, false) : showPage(1)

  /** The publisher's series once the index confirms the current episode. */
  async function series() {
    await ready
    return currentSeries
  }

  async function markCurrentWatched() {
    const confirmed = await series()
    if (lifetime.aborted) return
    if (!confirmed || !options.current) throw new Error('Current episode is missing from the published index')
    await options.history.update(confirmed, options.current, true)
  }
  return { ready, series, markCurrentWatched }
}
