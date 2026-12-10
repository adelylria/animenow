import assert from 'node:assert/strict'
import { test } from 'node:test'
import { jkPlayerReport, watchJKAnime } from '../src/playback/jkanime-events.ts'

const publisher = 'https://jkanime.net'

test('reads the reports of the player script', () => {
  assert.deepEqual(jkPlayerReport({ type: 'animenow:jk-progress', time: 3, duration: 1400 }),
    { kind: 'progress', time: 3, duration: 1400 })
  assert.deepEqual(jkPlayerReport({ type: 'animenow:jk-ended', time: '3' }),
    { kind: 'ended', time: Number.NaN, duration: Number.NaN })
  for (const data of ['animenow:jk-video-ended', null, 0, {}, { type: 'animenow:jk-seek', time: 3 },
    { type: 'animenow:jk-' }, { type: 'animenow:jk-ready ' }]) {
    assert.equal(jkPlayerReport(data), undefined, JSON.stringify(data))
  }
})

function fixture(start = 0) {
  const listeners = []
  globalThis.window = { addEventListener: (type, fn) => type === 'message' && listeners.push(fn) }
  const sent = []
  const contentWindow = { postMessage: (data, origin) => sent.push([data, origin]) }
  const message = (data, overrides = {}) => listeners.forEach(fn => fn({
    isTrusted: true, origin: publisher, source: contentWindow, data, ...overrides,
  }))
  const report = (type, time) => message({ type: 'animenow:jk-' + type, time, duration: 1400 })
  const calls = []
  const events = {
    start,
    progress: (seconds, duration) => calls.push(['progress', seconds, duration]),
    paused: () => calls.push(['paused']),
    ended: () => calls.push(['ended']),
    seekable: seek => calls.push(['seekable', seek]),
  }
  watchJKAnime({ contentWindow }, events, new AbortController().signal)
  return { sent, message, report, calls }
}

test('moves a new video to the start and reports its playback', () => {
  const { sent, report, calls } = fixture(600)
  report('ready', 0)
  report('ready', 0)
  assert.deepEqual(sent, [[{ type: 'animenow:jk-seek', time: 600 }, publisher]], 'only the first video moves')
  report('progress', 600)
  report('paused', 601)
  report('ended', 1400)
  const [[kind, seek], ...rest] = calls
  assert.equal(kind, 'seekable')
  assert.deepEqual(rest, [['progress', 600, 1400], ['progress', 601, 1400], ['paused'], ['progress', 1400, 1400], ['ended']])
  seek(0)
  assert.deepEqual(sent.at(-1), [{ type: 'animenow:jk-seek', time: 0 }, publisher])
})

test('a video without a saved position stays at the beginning', () => {
  const { sent, report, calls } = fixture()
  report('ready', 0)
  assert.deepEqual(sent, [])
  assert.equal(calls[0][0], 'seekable')
})

test('ignores messages that do not come from this player', () => {
  const { message, calls } = fixture()
  const end = { type: 'animenow:jk-ended', time: 1400, duration: 1400 }
  message(end, { isTrusted: false })
  message(end, { origin: 'https://jkanime.net.example' })
  message(end, { source: {} })
  message('animenow:jk-video-ended')
  assert.deepEqual(calls, [])
})
