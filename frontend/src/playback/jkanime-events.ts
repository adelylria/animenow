// Follows the JKAnime players through the script animenow adds to their
// frames (frontend/embedded/jkanime-player.js).
import type { PlayerEvents } from './progress'

const jkOrigin = 'https://jkanime.net'
const prefix = 'animenow:jk-'
const kinds = ['ready', 'progress', 'paused', 'ended'] as const

export interface JKPlayerReport {
  kind: typeof kinds[number]
  time: number
  duration: number
}

function number(value: unknown) {
  return typeof value === 'number' ? value : Number.NaN
}

/** Reads a report of the player script. Its times are validated where they are used. */
export function jkPlayerReport(data: unknown): JKPlayerReport | undefined {
  if (!data || typeof data !== 'object') return
  const { type, time, duration } = data as Record<string, unknown>
  const kind = kinds.find(name => type === prefix + name)
  return kind && { kind, time: number(time), duration: number(duration) }
}

/** Reports the playback of a JKAnime player and moves a new video to the start position. */
export function watchJKAnime(frame: HTMLIFrameElement, events: PlayerEvents, signal: AbortSignal) {
  let ready = false
  const seek = (seconds: number) => frame.contentWindow?.postMessage({ type: prefix + 'seek', time: seconds }, jkOrigin)

  window.addEventListener('message', event => {
    if (!event.isTrusted || event.origin !== jkOrigin || event.source !== frame.contentWindow) return
    const report = jkPlayerReport(event.data)
    if (!report) return
    if (report.kind === 'ready') {
      // Only the first video moves; a later one belongs to the same viewing.
      if (ready) return
      ready = true
      if (events.start > 0) seek(events.start)
      events.seekable(seek)
      return
    }
    events.progress(report.time, report.duration)
    if (report.kind === 'paused') events.paused()
    else if (report.kind === 'ended') events.ended()
  }, { signal })
}
