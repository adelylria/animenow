'use strict'

function sharedFile(publicURL, signal) {
  const match = /^https:\/\/mega\.nz\/(?:file|embed)\/([\w-]{8})#([\w-]{43})$/.exec(publicURL)
  if (!match) throw new Error('Se necesita un enlace público de archivo de MEGA con su clave.')
  const api = new mega.API(false, {
    fetch(input, init) {
      // Only the SDK's API and HTTPS download URLs are requested. The file key
      // stays in this worker. This signal cancels both metadata and data fetches.
      if (new URL(input).protocol !== 'https:') throw new Error('MEGA requiere HTTPS.')
      return fetch(input, { ...init, signal, credentials: 'omit', referrerPolicy: 'no-referrer' })
    },
  })
  return mega.File.fromURL('https://mega.nz/file/' + match[1] + '#' + match[2], { api })
}

async function openMegaSource(publicURL, signal) {
  const file = sharedFile(publicURL, signal)
  await file.loadAttributes()
  if (!Number.isSafeInteger(file.size) || file.size < 1) throw new Error('MEGA devolvió un tamaño de vídeo inválido.')
  const extension = file.name?.split('.').pop()?.toLowerCase()
  const type = { webm: 'video/webm', mov: 'video/quicktime', m4v: 'video/mp4' }[extension] || 'video/mp4'
  return {
    size: file.size, name: file.name, type,
    async read(start, end, blockSignal) {
      // MEGAJS 1.3.10 treats end=0 as "to EOF". Fetch two bytes for a
      // 0-0 probe, then return one. Even the SDK's AES alignment stays bounded.
      const last = end === 0 && file.size > 1 ? 1 : end
      const download = sharedFile(publicURL, blockSignal)
      const bytes = await download.downloadBuffer({
        start, end: last, forceHttps: true,
        maxConnections: 2, initialChunkSize: STREAM_BLOCK_SIZE + 16,
        maxChunkSize: STREAM_BLOCK_SIZE + 16,
        handleRetries(_attempt, error, done) { done(error) },
      })
      if (bytes.byteLength !== last - start + 1) throw new Error('MEGA devolvió un bloque incompleto.')
      return bytes.subarray(0, end - start + 1)
    },
  }
}
