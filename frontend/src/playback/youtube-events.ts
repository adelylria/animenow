// Detects the end of an embedded YouTube video through the player's postMessage
// protocol, without loading YouTube's API script into the app's own page.

const youtubeOrigin = 'https://www.youtube.com'
const endedState = 0
const subscribeEvery = 250
const subscribeAttempts = 40

/** Player address with the message API enabled for this page's origin. */
export function youtubePlayerURL(url: string, origin: string) {
  return url + '?' + new URLSearchParams({ enablejsapi: '1', origin })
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

/** Returns the player state carried by a message from the embedded player. */
export function youtubeState(data: unknown): number | undefined {
  const message = playerMessage(data)
  if (message?.event === 'onStateChange') return integer(message.info)
  if (message?.event === 'infoDelivery') return integer((message.info as { playerState?: unknown } | null)?.playerState)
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
 * Calls ended each time the video reaches its end, and failed when the
 * player refuses to play it. The player only reports its state after the
 * page subscribes, and it can miss a subscription sent while it is still
 * starting, so the request repeats until it answers.
 */
export function watchYouTubeEnd(frame: HTMLIFrameElement, ended: () => void, signal: AbortSignal,
  failed: (code: number) => void = () => {}) {
  let state: number | undefined
  let answered = false
  let timer: ReturnType<typeof setInterval> | undefined
  const stop = () => clearInterval(timer)
  signal.addEventListener('abort', stop, { once: true })

  window.addEventListener('message', event => {
    if (!event.isTrusted || event.origin !== youtubeOrigin || event.source !== frame.contentWindow) return
    answered = true
    stop()
    const error = youtubeError(event.data)
    if (error !== undefined) return failed(error)
    const next = youtubeState(event.data)
    if (next === undefined) return
    const finished = next === endedState && state !== endedState
    state = next
    if (finished) ended()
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
