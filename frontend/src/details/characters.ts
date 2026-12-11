import { animePath } from '../catalog/identity'
import { getJSON } from '../shared/api'
import { button, byID, creditLink, el } from '../shared/dom'
import { firstRowPlaceholder, mountFirstRow } from '../shared/first-row'
import { t } from '../shared/i18n'
import { loadView } from '../shared/page'
import { poster } from '../shared/poster'

/** Someone in a series, as its publisher presents them. */
interface Character {
  name: string
  /** "main" or "supporting", when the publisher says. */
  role?: string
  image?: string
  /** Plain text whose lines are separated by "\n". */
  description?: string
}

/** The characters of a series, the main ones first. url is the publisher's list. */
interface Cast {
  characters?: Character[]
  url?: string
}

const roles = new Map<string, [string, string]>([
  ['main', ['Principal', 'Principal']],
  ['supporting', ['Secundario', 'Secundari']],
])

/** The empty cards while the cast loads: a row of the widest grid. */
const placeholderCount = 6

function roleName(role = '') {
  const names = roles.get(role)
  return names ? t(...names) : ''
}

/** How the cast shows its first row and the button that opens it. */
function castRow() {
  return { className: 'character-list', toggleClass: 'schedule-option character-toggle', more: t('Ver todos', 'Mostra’ls tots') }
}

function portrait(character: Character, loading: HTMLImageElement['loading']) {
  return poster(character.image, '', loading, t('Sin imagen', 'Sense imatge'))
}

/** Opens the sheet of a character in the dialog: their picture, role and biography. */
function characterSheet(dialog: HTMLDialogElement, signal: AbortSignal) {
  let opener: HTMLElement | undefined
  const close = button('×', () => dialog.close(), 'dialog-close')
  close.setAttribute('aria-label', t('Cerrar', 'Tanca'))
  // A click on the backdrop lands on the dialog itself; the sheet covers the rest of it.
  dialog.addEventListener('click', event => {
    if (event.target === dialog) dialog.close()
  }, { signal })
  dialog.addEventListener('close', () => opener?.focus(), { signal })
  addEventListener('hashchange', () => dialog.close(), { signal })
  signal.addEventListener('abort', () => dialog.close(), { once: true })

  return (character: Character, card: HTMLElement) => {
    opener = card
    const name = el('h2', 'character-name', character.name)
    name.id = 'character-name'
    const biography = el('div', 'character-bio')
    // The publisher writes the biographies in Spanish.
    biography.lang = 'es'
    biography.append(...(character.description ?? '').split('\n').map(line => el('p', '', line)))
    const text = el('div')
    text.append(name, el('p', 'character-role', roleName(character.role)), biography)
    const sheet = el('div', 'character-sheet')
    sheet.append(portrait(character, 'eager'), text)
    // The bar keeps the button in reach while a long biography scrolls.
    const bar = el('div', 'dialog-bar')
    bar.append(close)
    dialog.replaceChildren(bar, sheet)
    dialog.showModal()
  }
}

/** A character's card. It opens their sheet when the publisher has a biography. */
function characterCard(character: Character, open: (character: Character, card: HTMLElement) => void) {
  const card: HTMLElement = character.description
    ? button('', () => open(character, card), 'poster-card character-card')
    : el('div', 'poster-card character-card')
  if (character.description) card.setAttribute('aria-haspopup', 'dialog')
  card.title = character.name
  card.append(portrait(character, 'lazy'), el('span', 'poster-title', character.name),
    el('span', 'poster-meta', roleName(character.role)))
  return card
}

/**
 * Personajes: the cast of the series, one row of it until the viewer asks for
 * all. It loads once it comes near the screen, and leaves when the publisher
 * lists no one.
 */
export function mountCharacters(id: string, signal: AbortSignal) {
  const section = byID('detail-characters')
  const body = byID('characters-body')
  const open = characterSheet(byID<HTMLDialogElement>('character-dialog'), signal)
  const placeholder = () => {
    const room = firstRowPlaceholder(placeholderCount, castRow())
    // The room of the credit below the cards.
    room.append(el('p', 'source-credit', ' '))
    return room
  }

  function render(cast: Cast) {
    const characters = cast.characters ?? []
    section.hidden = characters.length === 0
    if (section.hidden) return
    const cards = characters.map(character => characterCard(character, open))
    mountFirstRow(body, cards, { ...castRow(), id: 'character-list', stateKey: 'charactersOpen' }, signal)
    const credit = el('p', 'source-credit')
    credit.append(t('Fuente: ', 'Font: '), creditLink('JKAnime', cast.url ?? ''))
    body.append(credit)
  }

  const watcher = new IntersectionObserver(entries => {
    if (!entries.some(entry => entry.isIntersecting)) return
    watcher.disconnect()
    void loadView(body, signal, {
      loading: t('Cargando personajes…', 'S’estan carregant els personatges…'),
      failed: t('No se pudieron cargar los personajes.', 'No s’han pogut carregar els personatges.'),
    }, () => getJSON<Cast>(animePath(id) + '/personajes', signal), render, placeholder)
  }, { rootMargin: '0px 0px 50% 0px' })
  signal.addEventListener('abort', () => watcher.disconnect(), { once: true })
  body.replaceChildren(placeholder())
  section.hidden = false
  watcher.observe(section)
}
