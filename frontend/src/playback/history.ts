const endpoint = '/api/history/watched'

interface EpisodeState {
  watched?: boolean
  saving?: boolean
  reading?: Promise<void>
}

// Both indexes for an open anime share the same persisted state and pending reads.
export function watchedHistory(lifetime: AbortSignal) {
  const episodes = new Map<string, EpisodeState>()
  const listeners = new Set<() => void>()

  function episode(series: string, number: string) {
    const key = series + '/' + number
    let state = episodes.get(key)
    if (!state) {
      state = {}
      episodes.set(key, state)
    }
    return state
  }

  function notify() {
    for (const listener of listeners) listener()
  }

  function subscribe(listener: () => void, signal: AbortSignal) {
    if (signal.aborted) return
    listeners.add(listener)
    signal.addEventListener('abort', () => listeners.delete(listener), { once: true })
  }

  async function read(series: string, entries: Map<string, EpisodeState>) {
    const query = new URLSearchParams({ series, episodes: [...entries.keys()].join(',') })
    const response = await fetch(endpoint + '?' + query, { signal: lifetime, cache: 'no-store' })
    if (!response.ok) throw new Error('Watched history could not be read')
    const data = await response.json() as { watched?: unknown }
    if (!Array.isArray(data?.watched)) throw new Error('Invalid watched history')
    lifetime.throwIfAborted()
    const watched = new Set(data.watched)
    for (const [number, state] of entries) state.watched ??= watched.has(number)
    notify()
  }

  async function load(series: string, numbers: Iterable<string>) {
    const pending = new Set<Promise<void>>()
    const missing = new Map<string, EpisodeState>()
    for (const number of numbers) {
      const state = episode(series, number)
      if (state.watched !== undefined) continue
      if (state.reading) pending.add(state.reading)
      else missing.set(number, state)
    }
    if (missing.size) {
      const reading = read(series, missing).finally(() => {
        for (const state of missing.values()) delete state.reading
      })
      for (const state of missing.values()) state.reading = reading
      pending.add(reading)
    }
    await Promise.all(pending)
  }

  async function update(series: string, number: string, watched: boolean) {
    const state = episode(series, number)
    if (state.saving || state.watched === watched) return
    state.saving = true
    notify()
    try {
      const response = await fetch(endpoint, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ series, episode: number, watched }),
      })
      if (response.status !== 204) throw new Error('Watched history could not be saved')
      state.watched = watched
    } finally {
      delete state.saving
      notify()
    }
  }

  return { episode, load, subscribe, update }
}

export type WatchedHistory = ReturnType<typeof watchedHistory>
