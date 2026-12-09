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

function nextCheck(value: PublishedCount | undefined, previous: CardCheck | undefined, now: number): CardCheck {
  if (value?.status === PublishedStatus.Complete) {
    return { value, expires: now + 60_000, due: Infinity, failures: 0 }
  }
  const failures = (previous?.failures ?? 0) + 1
  const due = now + Math.min(60_000, 2_000 * 2 ** Math.min(failures - 1, 5))
  return { value: unknown, expires: due, due, failures }
}

function batchURL(ids: string[]) {
  // Kitsu IDs are decimal strings; keep the key stable without rounding long IDs.
  const ordered = [...ids].sort((a, b) => a.length - b.length || a.localeCompare(b))
  return '/api/catalog/published?' + new URLSearchParams({ ids: ordered.join(',') })
}

export function loadPublishedCounts(cards: CatalogCard[], signal: AbortSignal) {
  const visible = new Map<Element, string>()
  const checks = new Map<string, CardCheck>()
  const elements = new Map<Element, CatalogCard>(cards.map(card => [card.item, card]))
  let active: { ids: string[]; controller: AbortController } | undefined
  let timer: ReturnType<typeof setTimeout>

  function due(id: string) {
    return checks.get(id)?.due ?? 0
  }

  function candidates() {
    // Unseen cards (due = 0) go first, then the oldest due continuation.
    return [...new Set(visible.values())].filter(id => due(id) !== Infinity).sort((a, b) => due(a) - due(b))
  }

  function schedule() {
    clearTimeout(timer)
    if (signal.aborted || document.hidden || active) return
    const [first] = candidates()
    if (first) timer = setTimeout(() => void nextBatch(), Math.max(minInterval, due(first) - Date.now()))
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
    const onScreen = new Set(visible.values())
    if (active && (document.hidden || !active.ids.some(id => onScreen.has(id)))) active.controller.abort()
    schedule()
  }

  function refreshIfExpired(id: string) {
    const check = checks.get(id)
    if (check?.due === Infinity && check.expires <= Date.now()) checks.delete(id)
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
    const hit = recent.get(card.id)
    if (hit && hit.expires > now) {
      checks.set(card.id, hit)
      card.display(hit.value)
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
