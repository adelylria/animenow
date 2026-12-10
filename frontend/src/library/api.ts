import { getJSON, sendJSON } from '../shared/api'
import { orderedWrites } from '../shared/ordered-writes'

const base = '/api/library'
// Reads see the changes requested before them, unless one takes longer than this.
const changes = orderedWrites(3000)

/** What the library needs to show and open a publisher's series. */
export interface SeriesSnapshot {
  /** Publisher ID reported by the episode index. */
  series: string
  /** Catalog entry that opens the series. */
  anime: string
  slug: string
  title: string
  cover: string
}

export interface Position {
  seconds: number
  duration: number
}

export interface LibraryEntry extends SeriesSnapshot {
  following: boolean
  /** The series belongs among the episodes in progress. */
  continue: boolean
  /** Highest watched episode. */
  watched?: string
  resume?: Position & { episode: string }
  updated: number
}

export interface UpcomingEpisode {
  episode?: { number: string; title?: string; thumbnail?: string }
  latest: string
  unavailable?: boolean
}

/** A series and the episode after which to look, or "" for its first episode. */
export interface UpcomingRequest {
  anime: string
  after: string
}

/** Loads the series a change applies to; without one the change sends nothing. */
export type SnapshotSource = () => Promise<SeriesSnapshot | undefined>

async function read<T>(path: string, signal: AbortSignal) {
  await changes.settled()
  // Never reuse a response: every change in the app alters them.
  return getJSON<T>(path, signal, () => false)
}

function change(path: string, body: () => Promise<object | undefined>, keepalive = false) {
  return changes.write(async () => {
    const value = await body()
    if (value) await sendJSON(base + path, value, { keepalive })
  })
}

function seriesChange(path: string, snapshot: SnapshotSource, details: object, keepalive = false) {
  return change(path, async () => {
    const value = await snapshot()
    return value && { ...value, ...details }
  }, keepalive)
}

export async function readLibrary(signal: AbortSignal) {
  const { entries } = await read<{ entries: LibraryEntry[] }>(base, signal)
  return entries
}

export function readWatched(series: string, episodes: Iterable<string>, signal: AbortSignal) {
  const query = new URLSearchParams({ series, episodes: [...episodes].join(',') })
  return read<{ watched?: unknown; saved?: unknown }>(base + '/watched?' + query, signal)
}

export function readPosition(series: string, episode: string, signal: AbortSignal) {
  return read<Position>(base + '/position?' + new URLSearchParams({ series, episode }), signal)
}

export function saveSeries(snapshot: SnapshotSource) {
  return seriesChange('/series', snapshot, {})
}

export function setWatched(snapshot: SnapshotSource, episode: string, watched: boolean) {
  return seriesChange('/watched', snapshot, { episode, watched })
}

export function setFollowing(snapshot: SnapshotSource, following: boolean) {
  return seriesChange('/following', snapshot, { following })
}

export function dismiss(series: string) {
  return change('/dismissed', async () => ({ series }))
}

/** Positions use keepalive, so the last one arrives while the window closes. */
export function savePosition(snapshot: SnapshotSource, episode: string, position: Position) {
  return seriesChange('/position', snapshot, { episode, ...position }, true)
}

export function upcomingKey({ anime, after }: UpcomingRequest) {
  return anime + '@' + after
}

// The server resolves each batch in parallel and serializes requests per source.
const upcomingBatch = 6
// A cache key must not depend on the viewer's locale, so keys sort by code unit.
const byCodeUnit = (a: string, b: string) => Number(a > b) - Number(a < b)

/**
 * Resolves the following episodes in batches, in the given order, so the first
 * cards fill in first. Each batch URL lists its keys sorted, so the same set
 * always shares one cache entry, and a key changes as soon as another episode
 * is watched.
 */
export async function upcomingEpisodes(requests: UpcomingRequest[], signal: AbortSignal,
  received: (rows: Map<string, UpcomingEpisode>) => void = () => {}) {
  const keys = [...new Set(requests.map(upcomingKey))]
  const found = new Map<string, UpcomingEpisode>()
  for (let i = 0; i < keys.length; i += upcomingBatch) {
    const batch = keys.slice(i, i + upcomingBatch).sort(byCodeUnit)
    let rows: Record<string, UpcomingEpisode> = {}
    try {
      rows = await getJSON<Record<string, UpcomingEpisode>>('/api/episode-index/upcoming?' +
        new URLSearchParams({ items: batch.join(',') }), signal, result => !Object.values(result).some(row => row.unavailable))
    } catch {
      // A failed batch leaves its series unresolved; the next one may still work.
      signal.throwIfAborted()
    }
    const resolved = new Map(batch.filter(key => rows[key]).map(key => [key, rows[key]]))
    for (const [key, row] of resolved) found.set(key, row)
    received(resolved)
  }
  return found
}
