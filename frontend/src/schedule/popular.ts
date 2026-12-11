import type { FollowedSeries } from '../library/followed'
import { firstRowPlaceholder, mountFirstRow } from '../shared/first-row'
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

/** How the ranking shows its first row and the button that opens it. */
function rankingRow() {
  return { className: 'popular-list', toggleClass: 'schedule-option popular-toggle', more: t('Ver todas', 'Mostra-les totes') }
}

/** Keeps the room of the ranking while it loads, so the latest episodes do not move. */
export function popularPlaceholder() {
  return firstRowPlaceholder(rankingSize, rankingRow())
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
  mountFirstRow(root, cards, { ...rankingRow(), id: 'popular-list', stateKey: 'popularOpen' }, signal)
}
