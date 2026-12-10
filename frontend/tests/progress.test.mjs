import assert from 'node:assert/strict'
import { test } from 'node:test'
import { formatPosition, resumeFrom, trackProgress } from '../src/playback/progress.ts'

function tracker(start = 0) {
  let clock = 0
  const calls = []
  const controller = new AbortController()
  const events = trackProgress({
    save: position => calls.push(['save', position]),
    completed: () => calls.push(['completed']),
    ended: () => calls.push(['ended']),
    seekable: seek => calls.push(['seekable', seek]),
  }, start, controller.signal, () => clock)
  return { events, calls, close: () => controller.abort(), advance: ms => { clock += ms } }
}

test('resumes only from the middle of an episode', () => {
  assert.equal(resumeFrom(), 0)
  assert.equal(resumeFrom({ seconds: 600, duration: 1400 }), 600)
  for (const position of [{ seconds: 9, duration: 1400 }, { seconds: 1260, duration: 1400 },
    { seconds: 600, duration: 0 }, { seconds: Number.NaN, duration: 1400 }]) {
    assert.equal(resumeFrom(position), 0, JSON.stringify(position))
  }
})

test('saves the position every 15 seconds, when paused and when closed', () => {
  const { events, calls, advance, close } = tracker(120)
  assert.equal(events.start, 120)
  events.progress(121, 1400)
  advance(14_999)
  events.progress(136, 1400)
  assert.deepEqual(calls, [])
  advance(1)
  events.progress(137, 1400)
  assert.deepEqual(calls, [['save', { seconds: 137, duration: 1400 }]])
  events.paused()
  assert.equal(calls.length, 1, 'nothing new to save')

  events.progress(140, 1400)
  events.paused()
  assert.deepEqual(calls.at(-1), ['save', { seconds: 140, duration: 1400 }])
  events.progress(150, 1400)
  close()
  assert.deepEqual(calls.at(-1), ['save', { seconds: 150, duration: 1400 }])

  events.progress(160, 1400)
  events.paused()
  events.ended()
  assert.equal(calls.length, 3, 'a closed player reports nothing')
})

test('completes once at 90 % and reports every end', () => {
  const { events, calls, close } = tracker()
  events.progress(1259, 1400)
  events.progress(1260, 1400)
  events.progress(1300, 1400)
  events.paused()
  events.ended()
  events.ended()
  close()
  assert.deepEqual(calls, [['completed'], ['ended'], ['ended']])
})

test('an end without progress reports still completes the episode', () => {
  const { events, calls } = tracker()
  events.ended()
  assert.deepEqual(calls, [['completed'], ['ended']])
})

test('ignores impossible reports', () => {
  const { events, calls, advance } = tracker()
  advance(60_000)
  for (const [seconds, duration] of [[Number.NaN, 1400], [10, Number.NaN], [-1, 1400], [10, 0], [10, Infinity]]) {
    events.progress(seconds, duration)
  }
  events.paused()
  assert.deepEqual(calls, [])
})

test('passes the seek control on while the player is open', () => {
  const { events, calls, close } = tracker()
  const seeks = []
  events.seekable(seconds => seeks.push(seconds))
  const [[kind, seek]] = calls
  assert.equal(kind, 'seekable')
  seek(0)
  assert.deepEqual(seeks, [0])
  close()
  events.seekable(() => {})
  assert.equal(calls.length, 1)
})

test('keeps the saved position until the player reaches it', () => {
  const { events, calls, advance } = tracker(600)
  events.progress(0.3, 1400)
  advance(20_000)
  events.progress(1, 1400)
  events.paused()
  assert.deepEqual(calls, [], 'the first moments before the jump are not saved')
  events.progress(599.4, 1400)
  events.paused()
  assert.deepEqual(calls, [['save', { seconds: 599.4, duration: 1400 }]])
})

test('starting over through the seek control saves earlier positions', () => {
  const { events, calls } = tracker(600)
  events.seekable(() => {})
  calls[0][1](0)
  events.progress(5, 1400)
  events.paused()
  assert.deepEqual(calls.at(-1), ['save', { seconds: 5, duration: 1400 }])
})

test('starting over is kept when the player closes before reporting it', () => {
  const { events, calls, close } = tracker(600)
  events.seekable(() => {})
  events.progress(600, 1400)
  calls[0][1](0)
  close()
  assert.deepEqual(calls.slice(1), [['save', { seconds: 0, duration: 1400 }]])
})

test('a player that never reaches the start still completes the episode', () => {
  const { events, calls } = tracker(600)
  events.progress(1300, 1400)
  assert.deepEqual(calls, [['completed']])
})

test('formats positions like a player', () => {
  assert.equal(formatPosition(0), '0:00')
  assert.equal(formatPosition(65.9), '1:05')
  assert.equal(formatPosition(3725), '1:02:05')
  assert.equal(formatPosition(-3), '0:00')
})
