import { button, el } from './dom'
import { t } from './i18n'

/** How a first-row grid names itself and keeps its choice. */
export interface FirstRowOptions {
  /** Names the grid, so the button can point at it. */
  id: string
  /** Classes of the grid besides poster-grid and first-row. */
  className: string
  /** Classes of the button. */
  toggleClass: string
  /** Where the history entry keeps whether the grid is open. */
  stateKey: string
  /** The label of the button while the grid shows only its first row. */
  more: string
}

/** A poster grid that shows its first row until it opens. */
export function firstRowGrid(cards: HTMLElement[], className: string) {
  const list = el('ul', 'poster-grid first-row ' + className)
  for (const card of cards) {
    const item = el('li')
    item.append(card)
    list.append(item)
  }
  return list
}

/**
 * Empty posters while the cards load. They keep the room of the first row and
 * of the button below it, so what follows does not move.
 */
export function firstRowPlaceholder(count: number, options: Pick<FirstRowOptions, 'className' | 'toggleClass' | 'more'>) {
  const room = el('div')
  room.setAttribute('aria-hidden', 'true')
  const list = firstRowGrid(Array.from({ length: count }, () => {
    const card = el('span', 'poster-card poster-placeholder')
    // A no-break space keeps the height of a line, where a plain space collapses.
    card.append(el('span', 'cover'), el('span', 'poster-title', ' '), el('span', 'poster-meta', ' '))
    return card
  }), options.className)
  const toggle = el('button', options.toggleClass, options.more)
  toggle.type = 'button'
  toggle.style.visibility = 'hidden'
  room.append(list, toggle)
  return room
}

/**
 * Shows the first row of the cards until the viewer asks for all of them. The
 * history entry keeps that choice. The button only shows when the row leaves
 * cards out, so root must be on screen.
 */
export function mountFirstRow(root: HTMLElement, cards: HTMLElement[], options: FirstRowOptions, signal: AbortSignal) {
  const list = firstRowGrid(cards, options.className)
  list.id = options.id
  let open = history.state?.[options.stateKey] === true
  const toggle = button('', () => {
    open = !open
    history.replaceState({ ...history.state, [options.stateKey]: open }, '')
    show()
  }, options.toggleClass)
  toggle.setAttribute('aria-controls', list.id)

  function show() {
    list.classList.toggle('is-open', open)
    toggle.setAttribute('aria-expanded', String(open))
    toggle.textContent = open ? t('Ver menos', 'Mostra’n menys') : options.more
  }

  function fit() {
    toggle.hidden = cards.length <= getComputedStyle(list).gridTemplateColumns.split(' ').length
  }

  show()
  root.replaceChildren(list, toggle)
  fit()
  addEventListener('resize', fit, { signal })
  return list
}
