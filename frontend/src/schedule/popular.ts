import type { FollowedSeries } from '../library/followed'
import { button, el } from '../shared/dom'
import { formatNumber, t } from '../shared/i18n'
import { seriesCard } from './cards'

/** A series in JKAnime's ranking of what its users are watching. */
export interface RankedSeries {
  title: string
  slug: string
  cover?: string
  /** The users who have saved the series as being watched. */
  watching?: number
}

export interface Popular {
  entries: RankedSeries[]
}

/** The number of series JKAnime ranks. */
const rankingSize = 12

function viewers(count: number) {
  if (count === 1) return t('1 espectador', '1 espectador')
  return formatNumber(count) + t(' espectadores', ' espectadors')
}

/** The label of the button while the list shows only its first row. */
function showAllLabel() {
  return t('Ver todas', 'Mostra-les totes')
}

/** A grid that shows its first row until it opens. */
function rankingList(cards: HTMLElement[]) {
  const list = el('ul', 'poster-grid first-row popular-list')
  for (const card of cards) {
    const item = el('li')
    item.append(card)
    list.append(item)
  }
  return list
}

/**
 * Empty posters while the ranking loads. They keep the room of the first row
 * and of the button below it, so the latest episodes do not move.
 */
export function popularPlaceholder() {
  const room = el('div')
  room.setAttribute('aria-hidden', 'true')
  const list = rankingList(Array.from({ length: rankingSize }, () => {
    const card = el('span', 'poster-card popular-placeholder')
    card.append(el('span', 'cover'), el('span', 'poster-title', ' '), el('span', 'poster-meta', ' '))
    return card
  }))
  const toggle = el('button', 'schedule-option popular-toggle', showAllLabel())
  toggle.type = 'button'
  toggle.style.visibility = 'hidden'
  room.append(list, toggle)
  return room
}

/**
 * Lo más visto: the series JKAnime's users are watching most, one row of them
 * until the viewer asks for all. The history entry keeps that choice.
 */
export function renderPopular(root: HTMLElement, data: Popular, followed: FollowedSeries, signal: AbortSignal) {
  const cards = data.entries.map((entry, index) => seriesCard({
    slug: entry.slug, title: entry.title, cover: entry.cover,
    badge: '#' + (index + 1),
    meta: entry.watching ? viewers(entry.watching) : undefined,
    id: 'popular/' + entry.slug,
  }, followed, 'popular'))
  const list = rankingList(cards)
  list.id = 'popular-list'
  let open = history.state?.popularOpen === true
  const toggle = button('', () => {
    open = !open
    history.replaceState({ ...history.state, popularOpen: open }, '')
    show()
  }, 'schedule-option popular-toggle')
  toggle.setAttribute('aria-controls', list.id)

  function show() {
    list.classList.toggle('is-open', open)
    toggle.setAttribute('aria-expanded', String(open))
    toggle.textContent = open ? t('Ver menos', 'Mostra’n menys') : showAllLabel()
  }

  // The button only shows when the row leaves series out.
  function fit() {
    toggle.hidden = cards.length <= getComputedStyle(list).gridTemplateColumns.split(' ').length
  }

  show()
  root.replaceChildren(list, toggle)
  fit()
  addEventListener('resize', fit, { signal })
}
