import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createContext, runInContext, Script } from 'node:vm'

const filename = fileURLToPath(new URL('../embedded/jkanime-player.js', import.meta.url))
const script = new Script(`(${readFileSync(filename, 'utf8')})(appOrigin)`, { filename })
const appOrigin = 'http://127.0.0.1:49152'
const publisher = 'https://jkanime.net'
const mediaEvents = ['loadedmetadata', 'timeupdate', 'pause', 'ended']

function observe({ origin = publisher, pathname = '/jkplayer/umv', frame = 'direct' } = {}) {
  const messages = []
  const listeners = new Map()
  const windowListeners = new Map()
  // Messages are cloned like postMessage does, into this test's realm.
  const parent = { postMessage: (data, target) => messages.push([structuredClone(data), target]) }
  const top = frame === 'nested' ? {} : parent
  class Video {
    constructor({ matches = true } = {}) {
      Object.assign(this, { currentTime: 0, duration: 1400, ended: false })
      this.matches = () => matches
    }
  }
  const player = new Video()
  const context = createContext({
    appOrigin, location: { origin, pathname }, parent, top, HTMLVideoElement: Video,
    addEventListener: (type, listener) => windowListeners.set(type, listener),
    document: {
      addEventListener: (type, listener, options) => listeners.set(type, { listener, options }),
      querySelector: () => player,
    },
  })
  if (frame === 'top') runInContext('parent = top = globalThis', context)
  script.runInContext(context)
  const dispatch = (type, target = player, isTrusted = true) => listeners.get(type).listener({ isTrusted, target })
  const receive = (data, overrides = {}) => windowListeners.get('message')({
    isTrusted: true, origin: appOrigin, source: parent, data, ...overrides,
  })
  return { messages, listeners, windowListeners, player, Video, dispatch, receive }
}

const report = (type, time, duration = 1400) => [{ type: 'animenow:jk-' + type, time, duration }, appOrigin]

test('only the published players in direct child frames are observed', () => {
  for (const options of [{ origin: 'https://other.example' }, { pathname: '/jkplayer/other' },
    { frame: 'top' }, { frame: 'nested' }]) {
    const { listeners, windowListeners } = observe(options)
    assert.equal(listeners.size + windowListeners.size, 0)
  }
  for (const pathname of ['/jkplayer/um', '/jkplayer/umv', '/jkplayer/tengu']) {
    const { listeners } = observe({ pathname })
    assert.deepEqual([...listeners.keys()], mediaEvents)
    for (const type of mediaEvents) assert.ok(listeners.get(type).options.capture, type + ' must be observed while capturing')
  }
})

test('reports the player video to the app origin', () => {
  const { messages, player, dispatch } = observe()
  dispatch('loadedmetadata')
  player.currentTime = 0.25
  dispatch('timeupdate')
  player.currentTime = 1.1
  dispatch('timeupdate')
  player.currentTime = 1.3
  dispatch('timeupdate')
  dispatch('pause')
  player.currentTime = 1400
  player.ended = true
  dispatch('pause')
  dispatch('ended')
  assert.deepEqual(messages, [report('ready', 0), report('progress', 0.25), report('progress', 1.3),
    report('paused', 1.3), report('ended', 1400)])
})

test('ignores events that do not come from the player video', () => {
  const { messages, Video, dispatch } = observe()
  for (const type of mediaEvents) {
    dispatch(type, new Video(), false)
    dispatch(type, {})
    dispatch(type, new Video({ matches: false }))
  }
  dispatch('ended')
  assert.deepEqual(messages, [], 'an end is only reported once the video has ended')
})

test('moves the video only when the app asks', () => {
  const { player, receive } = observe()
  const seek = time => ({ type: 'animenow:jk-seek', time })
  for (const [data, overrides] of [[seek(600), { isTrusted: false }], [seek(600), { origin: publisher }],
    [seek(600), { source: {} }], [seek(-1)], [seek('600')], [seek(Infinity)], [{ type: 'animenow:jk-other', time: 600 }],
    ['animenow:jk-seek'], [null]]) {
    receive(data, overrides)
  }
  assert.equal(player.currentTime, 0)
  receive(seek(600))
  assert.equal(player.currentTime, 600)
})
