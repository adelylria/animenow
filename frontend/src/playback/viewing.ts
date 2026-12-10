import { readPosition, savePosition as sendPosition, type Position } from '../library/api'
import type { SeriesContext } from '../library/series'

/** The episode on screen, as its players need it. */
export interface EpisodeViewing {
  /** Where the viewer left this episode, if anywhere. */
  position(signal: AbortSignal): Promise<Position | undefined>
  savePosition(position: Position): void
  markWatched(): Promise<void>
  /** The video ended in the player on stage, which stays until the signal aborts. */
  ended(stage: HTMLElement, signal: AbortSignal): void
}

interface IndexedEpisode {
  /** The publisher's series, once its index confirms the episode. */
  series(): Promise<string | undefined>
  markCurrentWatched(): Promise<void>
}

export function episodeViewing(index: IndexedEpisode, context: SeriesContext, episode: string,
  ended: EpisodeViewing['ended']): EpisodeViewing {
  async function snapshot() {
    const series = await index.series()
    return series ? context.snapshot(series) : undefined
  }

  return {
    async position(signal) {
      const series = await index.series()
      signal.throwIfAborted()
      return series ? readPosition(series, episode, signal) : undefined
    },
    // The library sends its changes in order, so a late position never follows the watched mark.
    savePosition(position) {
      sendPosition(snapshot, episode, position).catch(() => {})
    },
    markWatched: () => index.markCurrentWatched(),
    ended,
  }
}
