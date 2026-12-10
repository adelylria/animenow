import type { Position } from '../library/api'

/** Watching this share of an episode counts as having watched it. */
export const completedShare = 0.9
// Positions closer to the start are not worth resuming (the server agrees).
const minResume = 10
const saveEvery = 15_000

/** What a player reports while it plays an episode. */
export interface PlayerEvents {
  /** Where playback should start, in seconds. */
  readonly start: number
  progress(seconds: number, duration: number): void
  paused(): void
  ended(): void
  /** The player can move to another position, for example to start over. */
  seekable(seek: (seconds: number) => void): void
}

export interface ProgressHandlers {
  save(position: Position): void
  /** Called once, when the episode counts as watched. */
  completed(): void
  /** Called each time the video reaches its end. */
  ended(): void
  seekable?(seek: (seconds: number) => void): void
}

/** The position to resume from, or 0 to start at the beginning. */
export function resumeFrom(position?: Position) {
  if (!position || !Number.isFinite(position.duration) || position.duration <= 0) return 0
  const { seconds, duration } = position
  return seconds >= minResume && seconds < duration * completedShare ? seconds : 0
}

/**
 * Turns frequent player reports into occasional saved positions and a single
 * completion. Pausing or closing the player (aborting the signal) saves the
 * latest position at once.
 *
 * A player may report its first moments before it moves to the start
 * position, so earlier positions are not saved until it gets there or the
 * viewer moves it through the seek control.
 */
export function trackProgress(handlers: ProgressHandlers, start: number, signal: AbortSignal,
  now = () => Date.now()): PlayerEvents {
  let latest: Position | undefined
  let unsaved = false
  let savedAt = now()
  let completed = false
  let started = Number.isNaN(start) || start <= 0

  function save() {
    if (!unsaved || completed || !latest) return
    unsaved = false
    savedAt = now()
    handlers.save(latest)
  }

  function complete() {
    if (completed) return
    completed = true
    handlers.completed()
  }

  signal.addEventListener('abort', save, { once: true })

  const events: PlayerEvents = {
    start,
    progress(seconds, duration) {
      if (signal.aborted || !Number.isFinite(seconds) || !Number.isFinite(duration) || seconds < 0 || duration <= 0) return
      const position = Math.min(seconds, duration)
      if (position >= duration * completedShare) {
        complete()
        return
      }
      // Players that start at a whole second may land just before it.
      started ||= position >= start - 1
      if (!started) return
      latest = { seconds: position, duration }
      unsaved = true
      if (now() - savedAt >= saveEvery) save()
    },
    paused() {
      if (!signal.aborted) save()
    },
    ended() {
      if (signal.aborted) return
      complete()
      handlers.ended()
    },
    seekable(seek) {
      if (signal.aborted) return
      handlers.seekable?.(seconds => {
        started = true
        seek(seconds)
        // The player reports the new position a moment later; closing it
        // before then still keeps the viewer's choice.
        if (latest) events.progress(seconds, latest.duration)
      })
    },
  }
  return events
}

/** Formats a position as m:ss or h:mm:ss. */
export function formatPosition(seconds: number) {
  const total = Math.max(0, Math.floor(seconds))
  const [h, m, s] = [Math.floor(total / 3600), Math.floor(total / 60) % 60, total % 60]
  const pad = (n: number) => String(n).padStart(2, '0')
  return h ? h + ':' + pad(m) + ':' + pad(s) : m + ':' + pad(s)
}
