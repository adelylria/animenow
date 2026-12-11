import { getJSON } from '../shared/api'
import { PublishedStatus, type PublishedCount, type CatalogCard } from './card'

interface CardCheck {
  value: PublishedCount
  due: number
  expires: number
  failures: number
}

const unknown: PublishedCount = { count: 0, status: PublishedStatus.Unknown }
const recent = new Map<string, CardCheck>()
const minInterval = 120

function confirmed({ count, status }: PublishedCount, now: number): CardCheck {
  return { value: { count, status }, expires: now + 60_000, due: Infinity, failures: 0 }
}

function nextCheck(value: PublishedCount | undefined, previous: CardCheck | undefined, now: number): CardCheck {
  if (value?.status === PublishedStatus.Complete) return confirmed(value, now)
  const failures = (previous?.failures ?? 0) + 1
  const due = now + Math.min(60_000, 2_000 * 2 ** Math.min(failures - 1, 5))
  // A count the card already shows stays there until a newer one is confirmed.
  return { value: previous?.value ?? unknown, expires: due, due, failures }
}

/** The count a card starts with: a recent one, or the one its listing brought. */
function startingCheck(hit: CardCheck | undefined, listed: PublishedCount | undefined, now: number) {
  const current = hit && hit.expires > now ? hit : undefined
  if (current?.value.status === PublishedStatus.Complete || listed?.status !== PublishedStatus.Complete) return current
  const check = confirmed(listed, now)
  // A stale count shows at once and is read again as soon as its card's turn comes.
  return listed.stale ? { ...check, due: 0 } : check
}

function batchURL(ids: string[]) {
  // Kitsu IDs are decimal strings; keep the key stable without rounding long IDs.
  const ordered = [...ids].sort((a, b) => a.length - b.length || a.localeCompare(b))
  return '/api/catalog/published?' + new URLSearchParams({ ids: ordered.join(',') })
}

/**
 * Fills in the published episodes of a page of cards. Counts the listing
 * already knows show at once. The rest are read two at a time: first the cards
 * on screen, then the rest of the page in order, while the list is on screen.
 */
export function loadPublishedCounts(cards: CatalogCard[], signal: AbortSignal, listed: Record<string, PublishedCount> = {}) {
  const visible = new Map<Element, string>()
  const checks = new Map<string, CardCheck>()
  const elements = new Map<Element, CatalogCard>(cards.map(card => [card.item, card]))
  const order = [...new Set(cards.map(card => card.id))]
  let active: { ids: string[]; controller: AbortController } | undefined
  let timer: ReturnType<typeof setTimeout>

  function due(id: string) {
    return checks.get(id)?.due ?? 0
  }

  function candidates() {
    const onScreen = new Set(visible.values())
    if (!onScreen.size) return []
    // Within each group, unseen cards (due = 0) go before the ones waiting to retry.
    return order.filter(id => due(id) !== Infinity)
      .sort((a, b) => Number(!onScreen.has(a)) - Number(!onScreen.has(b)) || due(a) - due(b))
  }

  function schedule() {
    clearTimeout(timer)
    if (signal.aborted || document.hidden || active) return
    const next = Math.min(...candidates().map(due))
    if (next !== Infinity) timer = setTimeout(() => void nextBatch(), Math.max(minInterval, next - Date.now()))
  }

  async function nextBatch() {
    if (document.hidden || signal.aborted) return
    const now = Date.now()
    const ids = candidates().filter(id => due(id) <= now).slice(0, 2)
    if (!ids.length) return schedule()
    const controller = new AbortController()
    active = { ids, controller }
    let rows: Record<string, PublishedCount> = {}
    try {
      rows = await getJSON(batchURL(ids), controller.signal, () => false)
    } catch {
      // Transport failures leave this pass inconclusive and trigger backoff.
    } finally {
      active = undefined
    }
    if (!controller.signal.aborted) {
      for (const id of ids) {
        const check = nextCheck(rows[id], checks.get(id), Date.now())
        checks.set(id, check)
        recent.delete(id)
        recent.set(id, check)
      }
      while (recent.size > 128) recent.delete(recent.keys().next().value!)
      for (const card of cards) if (ids.includes(card.id)) card.display(checks.get(card.id)?.value)
    }
    schedule()
  }

  function onVisibilityChange() {
    // A batch under way finishes while the list stays on screen, even if its
    // cards scroll away: their counts are kept for the page.
    if (active && (document.hidden || !visible.size)) active.controller.abort()
    schedule()
  }

  function refreshIfExpired(id: string) {
    const check = checks.get(id)
    if (check?.due === Infinity && check.expires <= Date.now()) checks.set(id, { ...check, due: 0 })
  }

  const observer = new IntersectionObserver(entries => {
    for (const entry of entries) {
      const card = elements.get(entry.target)
      if (card && entry.isIntersecting) {
        if (!visible.has(entry.target)) refreshIfExpired(card.id)
        visible.set(entry.target, card.id)
      } else visible.delete(entry.target)
    }
    onVisibilityChange()
  })

  const now = Date.now()
  for (const card of cards) {
    const check = startingCheck(recent.get(card.id), listed[card.id], now)
    if (check) {
      checks.set(card.id, check)
      card.display(check.value)
    }
    observer.observe(card.item)
  }
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) new Set(visible.values()).forEach(refreshIfExpired)
    onVisibilityChange()
  }, { signal })
  signal.addEventListener('abort', () => {
    observer.disconnect()
    clearTimeout(timer)
    active?.controller.abort()
  }, { once: true })
}
