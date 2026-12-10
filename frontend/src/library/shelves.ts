import '../../styles/library.css'
import { routeHash, WatchGroup } from '../catalog/routes'
import { button, el } from '../shared/dom'
import { t } from '../shared/i18n'
import { shortcutLink } from '../shared/page'
import { poster } from '../shared/poster'
import {
  dismiss, setFollowing, upcomingEpisodes, upcomingKey,
  type LibraryEntry, type SeriesSnapshot, type UpcomingEpisode, type UpcomingRequest,
} from './api'

const continueLimit = 12

const Shelf = { Continue: 'continue', Following: 'following' } as const
type Shelf = typeof Shelf[keyof typeof Shelf]

interface CardState {
  /** The episode the card opens; without one it opens the anime's page. */
  episode?: string
  text: string
  fresh?: boolean
}

interface Card {
  item: HTMLLIElement
  /** Where to look for the following episode, when the card needs it. */
  request?: UpcomingRequest
  show(row?: UpcomingEpisode): void
}

function snapshotOf({ series, anime, slug, title, cover }: LibraryEntry): SeriesSnapshot {
  return { series, anime, slug, title, cover }
}

function animeHash(anime: string, episode?: string) {
  return routeHash({ id: anime, query: '', page: 1, watch: episode ? { number: episode, group: WatchGroup.Published } : undefined })
}

/** What a card offers once the following episode is known (row), or while it is not. */
function upcomingState(entry: LibraryEntry, shelf: Shelf, row?: UpcomingEpisode): CardState {
  const watched = entry.watched
  const known = row && !row.unavailable
  const next = known ? row.episode?.number : undefined
  if (next && watched === undefined) return { episode: next, text: t('Empieza: ep. ', 'Comença: ep. ') + next }
  if (next) return { episode: next, text: t('Siguiente: ep. ', 'Següent: ep. ') + next, fresh: shelf === Shelf.Following }
  if (known && watched !== undefined) return { text: t('Al día · ep. ', 'Al dia · ep. ') + watched }
  if (known) return { text: t('Sin episodios publicados', 'Sense episodis publicats') }
  if (watched !== undefined) return { text: t('Último visto: ep. ', 'Últim vist: ep. ') + watched }
  return { text: t('Ver la ficha', 'Mostra la fitxa') }
}

function progressBar({ seconds, duration }: { seconds: number; duration: number }) {
  const bar = el('span', 'library-progress')
  bar.setAttribute('aria-hidden', 'true')
  const fill = el('span')
  fill.style.width = Math.min(100, Math.max(0, seconds / duration * 100)).toFixed(1) + '%'
  bar.append(fill)
  return bar
}

function libraryCard(entry: LibraryEntry, shelf: Shelf, remove: (item: HTMLLIElement, control: HTMLButtonElement) => void): Card {
  const item = el('li', 'library-item')
  const link = el('a', 'library-card poster-card')
  link.dataset.nav = ''
  link.dataset.id = 'library/' + shelf + '/' + entry.series
  const cover = poster(entry.cover)
  const fresh = el('span', 'follow-marks')
  fresh.append(el('span', 'follow-mark is-new', t('Nuevo', 'Nou')))
  const meta = el('span', 'poster-meta library-next')
  cover.append(fresh)
  link.append(cover, el('strong', 'poster-title', entry.title), meta)

  const label = shelf === Shelf.Continue
    ? t('Quitar «', 'Treu «') + entry.title + t('» de Seguir viendo', '» de Continua mirant')
    : t('Dejar de seguir «', 'Deixa de seguir «') + entry.title + '»'
  const control = button('×', () => remove(item, control), 'library-remove')
  control.setAttribute('aria-label', label)
  control.title = label
  item.append(link, control)

  function render(state: CardState) {
    link.href = animeHash(entry.anime, state.episode)
    meta.textContent = state.text
    fresh.hidden = !state.fresh
    link.setAttribute('aria-label', [entry.title, state.fresh ? t('Nuevo', 'Nou') : '', state.text].filter(Boolean).join(' · '))
  }

  const resume = entry.resume
  if (resume) {
    cover.append(progressBar(resume))
    render({ episode: resume.episode, text: t('Continuar · ep. ', 'Continua · ep. ') + resume.episode })
    return { item, show: () => {} }
  }
  render(upcomingState(entry, shelf))
  return {
    item,
    request: { anime: entry.anime, after: entry.watched ?? '' },
    show: row => render(upcomingState(entry, shelf, row)),
  }
}

/** Fills the cards in as each batch of following episodes arrives. */
function resolveUpcoming(cards: Card[], signal: AbortSignal) {
  const waiting = new Map<string, Card[]>()
  for (const card of cards) {
    if (!card.request) continue
    const key = upcomingKey(card.request)
    waiting.set(key, [...waiting.get(key) ?? [], card])
  }
  if (!waiting.size) return
  const requests = cards.flatMap(card => card.request ? [card.request] : [])
  upcomingEpisodes(requests, signal, rows => {
    for (const [key, row] of rows) for (const card of waiting.get(key) ?? []) card.show(row)
  }).catch(() => {})
}

function leave(shelf: Shelf, entry: LibraryEntry) {
  return shelf === Shelf.Continue ? dismiss(entry.series) : setFollowing(async () => snapshotOf(entry), false)
}

function leftMessage(shelf: Shelf, title: string) {
  return shelf === Shelf.Continue
    ? t('Se ha quitado «', 'S’ha tret «') + title + t('» de Seguir viendo.', '» de Continua mirant.')
    : t('Has dejado de seguir «', 'Has deixat de seguir «') + title + '».'
}

function shelfSection(shelf: Shelf, entries: LibraryEntry[], cards: Card[], signal: AbortSignal) {
  const section = el('section', 'library-section')
  const heading = el('h2', 'shelf-title', shelf === Shelf.Continue ? t('Seguir viendo', 'Continua mirant') : t('Series que sigues', 'Sèries que segueixes'))
  heading.id = 'library-' + shelf
  heading.tabIndex = -1
  section.setAttribute('aria-labelledby', heading.id)
  const list = el('ul', 'poster-grid library-grid')
  const status = el('p', 'library-status')
  status.setAttribute('role', 'status')

  async function remove(entry: LibraryEntry, item: HTMLLIElement, control: HTMLButtonElement) {
    if (control.disabled) return
    control.disabled = true
    try {
      await leave(shelf, entry)
    } catch (error) {
      control.disabled = false
      if (signal.aborted) return
      status.textContent = error instanceof Error ? error.message : t('No se pudo guardar el cambio.', 'No s’ha pogut desar el canvi.')
      return
    }
    if (signal.aborted) return
    const neighbour = item.nextElementSibling ?? item.previousElementSibling
    entries.splice(entries.indexOf(entry), 1)
    item.remove()
    status.textContent = leftMessage(shelf, entry.title)
    // The heading keeps the focus in an emptied list, whose message stays visible.
    const target = neighbour?.querySelector('a') ?? heading
    target.focus({ preventScroll: true })
  }

  for (const entry of entries) {
    const card = libraryCard(entry, shelf, (item, control) => void remove(entry, item, control))
    cards.push(card)
    list.append(card.item)
  }
  section.append(heading, list, status)
  return section
}

function emptyLibrary() {
  const note = el('p', 'library-empty', t(
    'Aquí aparecerán los episodios que empieces y las series que sigas con «☆\u00a0Seguir» desde su ficha.',
    'Aquí apareixeran els episodis que comencis i les sèries que segueixis amb «☆\u00a0Segueix» des de la seva fitxa.'))
  return [note, shortcutLink(t('Explorar el directorio', 'Explora el directori'), '#/catalogo')]
}

/**
 * Shows the episodes in progress and the followed series. The following
 * episodes resolve in the background, so the page never waits for them.
 */
export function mountShelves(container: HTMLElement, entries: LibraryEntry[], signal: AbortSignal) {
  const watching = entries.filter(entry => entry.continue).slice(0, continueLimit)
  const following = entries.filter(entry => entry.following)
  if (!watching.length && !following.length) {
    container.replaceChildren(...emptyLibrary())
    return
  }
  const cards: Card[] = []
  const shelves: [Shelf, LibraryEntry[]][] = [[Shelf.Continue, watching], [Shelf.Following, following]]
  container.replaceChildren(...shelves.filter(([, list]) => list.length)
    .map(([shelf, list]) => shelfSection(shelf, list, cards, signal)))
  resolveUpcoming(cards, signal)
}
