import { createCipheriv } from 'node:crypto'
import { readFileSync } from 'node:fs'

// Generate the moving pattern and tone with FFmpeg:
// ffmpeg -f lavfi -i testsrc2=size=480x270:rate=15 -f lavfi -i sine=frequency=440:sample_rate=44100 -t 24 -c:v libx264 -preset fast -crf 26 -g 15 -pix_fmt yuv420p -c:a aac -b:a 48k -movflags +faststart stream-sample.mp4
const id = 'LOCALmp4'
const sharedKey = Buffer.from(Array.from({ length: 32 }, (_, i) => i))
export const fixtureURL = 'https://mega.nz/file/' + id + '#' + sharedKey.toString('base64url')
export const sample = readFileSync(new URL('./stream-sample.mp4', import.meta.url))
const storage = 'https://fixture.userstorage.mega.co.nz/animenow-test'

function cdpResponse(status, type, body) {
  const headers = {
    'Content-Type': type,
    'Access-Control-Allow-Origin': '*',
    'Access-Control-Allow-Methods': 'POST, GET, OPTIONS',
    'Access-Control-Allow-Headers': 'Content-Type',
  }
  return {
    responseCode: status,
    responseHeaders: Object.entries(headers).map(([name, value]) => ({ name, value })),
    body: Buffer.from(body).toString('base64'),
  }
}

// Intercept only this fixture's requests. The worker loads the unmodified
// browser SDK, decrypts genuine MEGA wire-format attributes and decrypts
// ciphertext at the offset requested by the video element.
export function createMegaFixture() {
  const key = Buffer.from(sharedKey.subarray(0, 16))
  for (let i = 0; i < key.length; i++) key[i] ^= sharedKey[i + 16]
  const attr = Buffer.from('MEGA{"n":"Patrón de prueba.mp4"}')
  const padded = Buffer.alloc(Math.ceil(attr.length / 16) * 16)
  attr.copy(padded)
  const attrCipher = createCipheriv('aes-128-cbc', key, Buffer.alloc(16)).setAutoPadding(false)
  const at = Buffer.concat([attrCipher.update(padded), attrCipher.final()]).toString('base64url')
  const nonce = Buffer.alloc(16)
  sharedKey.copy(nonce, 0, 16, 24)
  const cipher = createCipheriv('aes-128-ctr', key, nonce)
  const ciphertext = Buffer.concat([cipher.update(sample), cipher.final()])
  const requests = []
  return {
    size: sample.length,
    requests,
    fulfill(request) {
      const url = new URL(request.url)
      if (url.origin === 'https://g.api.mega.co.nz' && url.pathname === '/cs') {
        if (request.method === 'OPTIONS') return cdpResponse(204, 'text/plain', '')
        if (request.method !== 'POST' || !request.postData) return null
        const [cmd] = JSON.parse(request.postData)
        if (cmd?.a !== 'g' || cmd.p !== id) return null
        const result = cmd.g ? { g: storage, s: sample.length } : { at, s: sample.length }
        return cdpResponse(200, 'application/json', JSON.stringify([result]))
      }
      if (!request.url.startsWith(storage + '/')) return null
      if (request.method === 'OPTIONS') return cdpResponse(204, 'text/plain', '')
      const match = /^\/animenow-test\/(\d+)-(\d+)$/.exec(url.pathname)
      if (!match) return cdpResponse(400, 'text/plain', '')
      const start = Number(match[1]), end = Number(match[2])
      requests.push({ start, end })
      if (start > end || end >= sample.length) return cdpResponse(416, 'text/plain', '')
      return cdpResponse(200, 'application/octet-stream', ciphertext.subarray(start, end + 1))
    },
  }
}
