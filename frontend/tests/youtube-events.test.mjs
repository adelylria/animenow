import assert from 'node:assert/strict'
import { test } from 'node:test'
import { watchYouTube, youtubeError, youtubePlayerURL, youtubeState, youtubeTimes } from '../src/playback/youtube-events.ts'

const player = 'https://www.youtube.com/embed/w57XU6mTD64'

test('the player address enables messages only for the app origin', () => {
  const url = new URL(youtubePlayerURL(player, 'http://127.0.0.1:41234'))
  assert.equal(url.origin + url.pathname, player)
  assert.deepEqual([...url.searchParams], [['enablejsapi', '1'], ['origin', 'http://127.0.0.1:41234']])
})

test('the player address starts at a whole second', () => {
  assert.equal(new URL(youtubePlayerURL(player, 'http://127.0.0.1:41234', 754.8)).searchParams.get('start'), '754')
  assert.equal(new URL(youtubePlayerURL(player, 'http://127.0.0.1:41234', 0.5)).searchParams.has('start'), false)
})

test('reads the player state from both message forms', () => {
  assert.equal(youtubeState('{"event":"onStateChange","info":0}'), 0)
  assert.equal(youtubeState('{"event":"infoDelivery","info":{"playerState":1,"currentTime":3}}'), 1)
  for (const data of ['{"event":"infoDelivery","info":{"currentTime":3}}', '{"event":"onReady","info":null}',
    '{"event":"onStateChange","info":"0"}', '{"event":"onStateChange","info":0.5}', 'not json', 'null', 0,
    { event: 'onStateChange', info: 0 }, '{"event":"onStateChange","info":0,"x":"' + 'a'.repeat(65536) + '"}']) {
    assert.equal(youtubeState(data), undefined, String(data).slice(0, 60))
  }
})

test('reads the times the player delivers', () => {
  assert.deepEqual(youtubeTimes('{"event":"infoDelivery","info":{"currentTime":3.5,"duration":1400}}'),
    { currentTime: 3.5, duration: 1400 })
  assert.deepEqual(youtubeTimes('{"event":"infoDelivery","info":{"currentTime":3.5}}'), { currentTime: 3.5, duration: undefined })
  for (const data of ['{"event":"infoDelivery","info":{"playerState":1}}', '{"event":"infoDelivery","info":{"currentTime":-1}}',
    '{"event":"infoDelivery","info":{"currentTime":"3"}}', '{"event":"infoDelivery","info":null}',
    '{"event":"onStateChange","info":{"currentTime":3}}', 'x']) {
    assert.equal(youtubeTimes(data), undefined, data)
  }
})

function fixture() {
  const listeners = { window: [], load: [] }
  globalThis.window = { addEventListener: (type, fn) => type === 'message' && listeners.window.push(fn) }
  const sent = []
  const contentWindow = { postMessage: (data, origin) => sent.push([data, origin]) }
  const frame = { contentWindow, addEventListener: (type, fn) => type === 'load' && listeners.load.push(fn) }
  const message = (data, overrides = {}) => listeners.window.forEach(fn => fn({
    isTrusted: true, origin: 'https://www.youtube.com', source: contentWindow, data: JSON.stringify(data), ...overrides,
  }))
  const load = () => listeners.load.forEach(fn => fn())
  const calls = []
  const events = {
    start: 0,
    progress: (seconds, duration) => calls.push(['progress', seconds, duration]),
    paused: () => calls.push(['paused']),
    ended: () => calls.push(['ended']),
    seekable: seek => calls.push(['seekable', seek]),
  }
  const count = name => calls.filter(([call]) => call === name).length
  return { frame, sent, message, load, events, calls, count }
}

test('subscribes after loading and reports each end once', t => {
  t.mock.timers.enable({ apis: ['setInterval'] })
  const { frame, sent, message, load, events, count } = fixture()
  const controller = new AbortController()
  watchYouTube(frame, events, controller.signal)
  load()
  t.mock.timers.tick(500)
  assert.equal(sent.length, 3)
  assert.deepEqual(JSON.parse(sent[0][0]), { event: 'listening', id: 1, channel: 'widget' })
  assert.equal(sent[0][1], 'https://www.youtube.com')

  message({ event: 'onReady' })
  t.mock.timers.tick(1000)
  assert.equal(sent.length, 3, 'stops subscribing once the player answers')

  message({ event: 'infoDelivery', info: { playerState: 1 } })
  message({ event: 'onStateChange', info: 0 })
  message({ event: 'infoDelivery', info: { playerState: 0 } })
  assert.equal(count('ended'), 1)
  message({ event: 'onStateChange', info: 1 })
  message({ event: 'onStateChange', info: 0 })
  assert.equal(count('ended'), 2, 'a replay that ends again counts')

  controller.abort()
  t.mock.timers.reset()
})

test('reports the position once the duration is known, pauses and seeks', () => {
  const { frame, sent, message, events, calls } = fixture()
  watchYouTube(frame, events, new AbortController().signal)
  message({ event: 'infoDelivery', info: { currentTime: 0 } })
  assert.deepEqual(calls, [], 'a position without a duration is not useful')
  message({ event: 'infoDelivery', info: { duration: 1400, currentTime: 0.5, playerState: 1 } })
  message({ event: 'infoDelivery', info: { currentTime: 600 } })
  message({ event: 'infoDelivery', info: { currentTime: 601, playerState: 2 } })
  message({ event: 'infoDelivery', info: { playerState: 2 } })
  const [[kind, seek], ...rest] = calls
  assert.equal(kind, 'seekable')
  assert.deepEqual(rest, [['progress', 0.5, 1400], ['progress', 600, 1400], ['progress', 601, 1400], ['paused']])

  seek(0)
  assert.deepEqual(JSON.parse(sent.at(-1)[0]), { event: 'command', func: 'seekTo', args: [0, true], id: 1, channel: 'widget' })
  assert.equal(sent.at(-1)[1], 'https://www.youtube.com')
})

test('ignores messages that do not come from this player', () => {
  const { frame, message, events, calls } = fixture()
  watchYouTube(frame, events, new AbortController().signal)
  const end = { event: 'onStateChange', info: 0 }
  message(end, { isTrusted: false })
  message(end, { origin: 'https://www.youtube.com.example' })
  message(end, { origin: 'https://www.youtube-nocookie.com' })
  message(end, { source: {} })
  assert.deepEqual(calls, [])
})

test('gives up subscribing when the player never answers', t => {
  t.mock.timers.enable({ apis: ['setInterval'] })
  const { frame, sent, load, events } = fixture()
  watchYouTube(frame, events, new AbortController().signal)
  load()
  t.mock.timers.tick(60_000)
  assert.equal(sent.length, 40)
  t.mock.timers.reset()
})

test('reads the error the player reports', () => {
  assert.equal(youtubeError('{"event":"onError","info":150,"channel":"widget","id":1}'), 150)
  for (const data of ['{"event":"onStateChange","info":0}', '{"event":"onError","info":"150"}', 'null', 'x', 150]) {
    assert.equal(youtubeError(data), undefined, String(data))
  }
})

test('reports a refused video instead of an end', () => {
  const { frame, message, events, calls } = fixture()
  const failures = []
  watchYouTube(frame, events, new AbortController().signal, code => failures.push(code))
  message({ event: 'onError', info: 150 })
  message({ event: 'onError', info: 150 }, { origin: 'https://www.youtube.com.example' })
  assert.deepEqual(failures, [150])
  assert.deepEqual(calls, [])
})
