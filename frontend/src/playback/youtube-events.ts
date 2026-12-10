// Follows an embedded YouTube video through the player's postMessage
// protocol, without loading YouTube's API script into the app's own page.
import type { PlayerEvents } from './progress'

const youtubeOrigin = 'https://www.youtube.com'
const endedState = 0
const pausedState = 2
const subscribeEvery = 250
const subscribeAttempts = 40

/** Player address with the message API enabled for this page's origin. */
export function youtubePlayerURL(url: string, origin: string, start = 0) {
  const query = new URLSearchParams({ enablejsapi: '1', origin })
  // The player only accepts whole seconds.
  if (start >= 1) query.set('start', String(Math.floor(start)))
  return url + '?' + query
}

interface PlayerMessage {
  event?: unknown
  info?: unknown
}

function playerMessage(data: unknown): PlayerMessage | undefined {
  if (typeof data !== 'string' || data.length > 65536) return
  try {
    const message: unknown = JSON.parse(data)
    return message && typeof message === 'object' ? message : undefined
  } catch {
    return undefined
  }
}

function integer(value: unknown) {
  return Number.isInteger(value) ? value as number : undefined
}

function seconds(value: unknown) {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : undefined
}

function deliveredInfo(message?: PlayerMessage) {
  return message?.event === 'infoDelivery' && message.info && typeof message.info === 'object'
    ? message.info as Record<string, unknown> : undefined
}

/** Returns the player state carried by a message from the embedded player. */
export function youtubeState(data: unknown): number | undefined {
  const message = playerMessage(data)
  if (message?.event === 'onStateChange') return integer(message.info)
  return integer(deliveredInfo(message)?.playerState)
}

/**
 * Returns the times a message from the embedded player carries. The player
 * only delivers the values that changed, so either one may be missing.
 */
export function youtubeTimes(data: unknown): { currentTime?: number; duration?: number } | undefined {
  const info = deliveredInfo(playerMessage(data))
  const times = { currentTime: seconds(info?.currentTime), duration: seconds(info?.duration) }
  return times.currentTime === undefined && times.duration === undefined ? undefined : times
}

/**
 * Returns the error code the embedded player reports, such as 101 or 150
 * when the owner does not allow the video on this site.
 */
export function youtubeError(data: unknown): number | undefined {
  const message = playerMessage(data)
  return message?.event === 'onError' ? integer(message.info) : undefined
}

/**
 * Reports the playback of an embedded video, and calls failed when the player
 * refuses to play it. The player only reports its state after the page
 * subscribes, and it can miss a subscription sent while it is still starting,
 * so the request repeats until it answers.
 */
export function watchYouTube(frame: HTMLIFrameElement, events: PlayerEvents, signal: AbortSignal,
  failed: (code: number) => void = () => {}) {
  let state: number | undefined
  let duration: number | undefined
  let answered = false
  let seekable = false
  let timer: ReturnType<typeof setInterval> | undefined
  const stop = () => clearInterval(timer)
  signal.addEventListener('abort', stop, { once: true })
  const command = (func: string, args: unknown[]) => frame.contentWindow?.postMessage(
    JSON.stringify({ event: 'command', func, args, id: 1, channel: 'widget' }), youtubeOrigin)

  function follow(data: unknown) {
    const times = youtubeTimes(data)
    if (times?.duration) duration = times.duration
    if (duration && !seekable) {
      seekable = true
      events.seekable(position => command('seekTo', [position, true]))
    }
    if (duration && times?.currentTime !== undefined) events.progress(times.currentTime, duration)
    const next = youtubeState(data)
    if (next === undefined || next === state) return
    state = next
    if (next === endedState) events.ended()
    else if (next === pausedState) events.paused()
  }

  window.addEventListener('message', event => {
    if (!event.isTrusted || event.origin !== youtubeOrigin || event.source !== frame.contentWindow) return
    answered = true
    stop()
    const error = youtubeError(event.data)
    if (error === undefined) follow(event.data)
    else failed(error)
  }, { signal })

  frame.addEventListener('load', () => {
    stop()
    answered = false
    let attempts = 0
    const subscribe = () => {
      if (answered || signal.aborted || ++attempts > subscribeAttempts) return stop()
      frame.contentWindow?.postMessage(JSON.stringify({ event: 'listening', id: 1, channel: 'widget' }), youtubeOrigin)
    }
    subscribe()
    timer = setInterval(subscribe, subscribeEvery)
  }, { signal })
}
