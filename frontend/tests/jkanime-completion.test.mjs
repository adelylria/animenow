import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createContext, runInContext, Script } from 'node:vm'

const filename = fileURLToPath(new URL('../embedded/jkanime-completion.js', import.meta.url))
const script = new Script(`(${readFileSync(filename, 'utf8')})(appOrigin)`, { filename })
const appOrigin = 'http://127.0.0.1:49152'
const publisher = 'https://jkanime.net'

function observe({ origin = publisher, pathname = '/jkplayer/umv', frame = 'direct' } = {}) {
  const messages = []
  const listeners = new Map()
  const parent = { postMessage: (...args) => messages.push(args) }
  const top = frame === 'nested' ? {} : parent
  class Video {
    constructor({ ended = true, matches = true } = {}) {
      this.ended = ended
      this.matches = () => matches
    }
  }
  const context = createContext({ appOrigin, location: { origin, pathname }, parent, top,
    document: { addEventListener: (type, listener, options) => listeners.set(type, { listener, options }) },
    HTMLVideoElement: Video })
  if (frame === 'top') runInContext('parent = top = globalThis', context)
  script.runInContext(context)
  return { messages, listeners, Video }
}

test('only the two published players in direct child frames are observed', () => {
  for (const options of [{ origin: 'https://other.example' }, { pathname: '/jkplayer/other' },
    { frame: 'top' }, { frame: 'nested' }]) {
    assert.equal(observe(options).listeners.size, 0)
  }
  for (const pathname of ['/jkplayer/um', '/jkplayer/umv']) {
    const ended = observe({ pathname }).listeners.get('ended')
    assert.ok(ended.options.capture, 'ended must be observed in the capture phase')
  }
})

test('only an actual end of the player video is reported to the app origin', () => {
  const { listeners, messages, Video } = observe()
  const { listener } = listeners.get('ended')
  listener({ isTrusted: false, target: new Video() })
  listener({ isTrusted: true, target: {} })
  listener({ isTrusted: true, target: new Video({ ended: false }) })
  listener({ isTrusted: true, target: new Video({ matches: false }) })
  assert.deepEqual(messages, [])
  listener({ isTrusted: true, target: new Video() })
  assert.deepEqual(messages, [['animenow:jk-video-ended', appOrigin]])
})
