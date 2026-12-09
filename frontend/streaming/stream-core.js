// Called by the classic service worker and exercised by the offline tests.
'use strict'

const STREAM_BLOCK_SIZE = 1024 * 1024

function byteRange(header, size) {
  if (header === null) return { start: 0, end: size - 1, partial: false }
  const match = /^bytes=(\d*)-(\d*)$/i.exec(header.trim())
  if (!match || size === 0 || (!match[1] && !match[2])) return null
  const limit = BigInt(size)
  if (!match[1]) {
    const suffix = BigInt(match[2])
    if (suffix === 0n) return null
    return { start: suffix >= limit ? 0 : Number(limit - suffix), end: size - 1, partial: true }
  }
  const first = BigInt(match[1])
  const last = match[2] ? BigInt(match[2]) : limit - 1n
  if (first >= limit || last < first) return null
  return { start: Number(first), end: last >= limit ? size - 1 : Number(last), partial: true }
}

class MediaRanges {
  constructor(source) {
    this.source = source
    this.active = null
  }

  stop() {
    this.active?.abort()
    this.active = null
  }

  respond(request) {
    const { source } = this
    const headers = new Headers({
      'Accept-Ranges': 'bytes',
      'Content-Type': source.type,
      'Cache-Control': 'no-store',
    })
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return new Response(null, { status: 405, headers: { Allow: 'GET, HEAD' } })
    }
    // Range modifies GET. HEAD reports the complete representation with no body.
    const range = byteRange(request.method === 'HEAD' ? null : request.headers.get('Range'), source.size)
    if (!range) {
      headers.set('Content-Range', 'bytes */' + source.size)
      headers.set('Content-Length', '0')
      return new Response(null, { status: 416, headers })
    }
    const { start, end, partial } = range
    headers.set('Content-Length', String(end - start + 1))
    if (partial) headers.set('Content-Range', 'bytes ' + start + '-' + end + '/' + source.size)
    const init = { headers, status: partial ? 206 : 200 }
    if (request.method === 'HEAD' || end < start) return new Response(null, init)
    this.stop()
    const transfer = new AbortController()
    this.active = transfer
    const cancelRequest = () => transfer.abort()
    const finish = () => {
      request.signal.removeEventListener('abort', cancelRequest)
      if (this.active === transfer) this.active = null
    }
    let position = start
    const body = new ReadableStream({
      start(controller) {
        transfer.signal.addEventListener('abort', () => {
          controller.error(transfer.signal.reason)
          finish()
        }, { once: true })
        if (request.signal.aborted) cancelRequest()
        else request.signal.addEventListener('abort', cancelRequest, { once: true })
      },
      async pull(controller) {
        const last = Math.min(end, position + STREAM_BLOCK_SIZE - 1)
        try {
          const bytes = await source.read(position, last, transfer.signal)
          if (transfer.signal.aborted) return
          if (bytes.byteLength !== last - position + 1) throw new Error('Bloque de vídeo incompleto.')
          controller.enqueue(bytes)
          position = last + 1
          if (position > end) {
            controller.close()
            finish()
          }
        } catch (error) {
          if (!transfer.signal.aborted) controller.error(error)
          finish()
        }
      },
      cancel: cancelRequest,
    }, { highWaterMark: 0 })
    return new Response(body, init)
  }
}
