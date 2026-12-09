'use strict'

const sessions = new Map()
const tokenFormat = /^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/
globalThis.addEventListener('install', event => event.waitUntil(globalThis.skipWaiting()))
globalThis.addEventListener('activate', event => event.waitUntil(globalThis.clients.claim()))

function forget(clientId, token) {
  const session = sessions.get(token)
  if (!session || session.clientId !== clientId) return
  sessions.delete(token)
  session.loading.abort()
  session.ranges?.stop()
}

function sessionFor(clientId, token, getLink) {
  const existing = sessions.get(token)
  if (existing) {
    if (existing.clientId !== clientId) throw new Error('La sesión pertenece a otra ventana.')
    return existing.ready
  }
  const session = { clientId, loading: new AbortController() }
  sessions.set(token, session)
  session.ready = (async () => {
    const publicURL = await getLink()
    session.loading.signal.throwIfAborted()
    const source = await openMegaSource(publicURL, session.loading.signal)
    session.loading.signal.throwIfAborted()
    session.ranges = new MediaRanges(source)
    return session.ranges
  })().catch(error => {
    if (sessions.get(token) === session) forget(clientId, token)
    throw error
  })
  return session.ready
}

// Service workers may be stopped while a video is paused. The window alone
// keeps its capability and supplies the share link again after a cold start.
async function recoverLink(clientId, token) {
  const client = await globalThis.clients.get(clientId)
  if (!client) throw new Error('La ventana se ha cerrado.')
  return new Promise((resolve, reject) => {
    const { port1, port2 } = new MessageChannel()
    const timeout = setTimeout(() => {
      port1.close()
      reject(new Error('Se ha cerrado la reproducción.'))
    }, 5000)
    port1.onmessage = ({ data }) => {
      clearTimeout(timeout)
      port1.close()
      if (typeof data?.publicURL === 'string') resolve(data.publicURL)
      else reject(new Error('La ventana ha cerrado la reproducción.'))
    }
    client.postMessage({ type: 'stream-recover', token }, [port2])
  })
}

globalThis.addEventListener('message', event => {
  const { data, source } = event
  if (event.origin !== globalThis.location.origin || source?.type !== 'window' ||
      source.frameType !== 'top-level' || !tokenFormat.test(data?.token)) return
  if (data.type === 'stream-close') {
    forget(source.id, data.token)
  } else if (data.type === 'stream-open' && event.ports[0]) {
    const reply = event.ports[0]
    event.waitUntil((async () => {
      try {
        const ranges = await sessionFor(source.id, data.token, () => data.publicURL)
        reply.postMessage({ name: ranges.source.name, size: ranges.source.size })
      } catch {
        reply.postMessage({ error: 'No se pudo abrir el archivo de MEGA. Comprueba el enlace, su clave y la conexión.' })
      } finally {
        reply.close()
      }
    })())
  }
})

globalThis.addEventListener('fetch', event => {
  const url = new URL(event.request.url)
  if (url.origin !== globalThis.location.origin || !url.pathname.startsWith('/stream/')) return
  const token = url.pathname.slice('/stream/'.length)
  event.respondWith((async () => {
    if (!tokenFormat.test(token) || !event.clientId || url.search) return new Response(null, { status: 404 })
    try {
      const ranges = await sessionFor(event.clientId, token, () => recoverLink(event.clientId, token))
      return ranges.respond(event.request)
    } catch {
      return new Response(null, { status: 410 })
    }
  })())
})
