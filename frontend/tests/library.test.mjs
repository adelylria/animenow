import assert from 'node:assert/strict'
import { test } from 'node:test'
import './support/typescript.mjs'

const { readLibrary, savePosition, setWatched, upcomingEpisodes } = await import('../src/library/api.ts')
const { followedBySlug, isNewEpisode } = await import('../src/library/followed.ts')
const { episodeViewing } = await import('../src/playback/viewing.ts')
const { orderedWrites } = await import('../src/shared/ordered-writes.ts')

const json = (body, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const request = key => {
  const at = key.lastIndexOf('@')
  return { anime: key.slice(0, at), after: key.slice(at + 1) }
}

function serveUpcoming(t, failing = []) {
  const batches = []
  t.mock.method(globalThis, 'fetch', async url => {
    const items = new URL(url, 'http://127.0.0.1').searchParams.get('items').split(',')
    batches.push(items)
    if (items.some(key => failing.includes(key))) return json({ error: 'no disponible' }, 503)
    return json(Object.fromEntries(items.map(key => [key, { episode: { number: 'after-' + key }, latest: '12' }])))
  })
  return batches
}

test('resolves the following episodes in sorted batches of unique keys', async t => {
  const batches = serveUpcoming(t, ['jk:broken@3'])
  const received = []
  const keys = ['jk:broken@3', 'jk:e@1', '42@3', 'jk:d@', '42@3', 'jk:c@2', 'jk:b@1', 'jk:a@1']
  const found = await upcomingEpisodes(keys.map(request), new AbortController().signal, rows => received.push([...rows.keys()]))
  assert.deepEqual(batches, [['42@3', 'jk:b@1', 'jk:broken@3', 'jk:c@2', 'jk:d@', 'jk:e@1'], ['jk:a@1']])
  assert.deepEqual(received, [[], ['jk:a@1']], 'a failed batch does not stop the next one')
  assert.deepEqual([...found.keys()], ['jk:a@1'])
})

test('the same set of series shares one request in any order', async t => {
  const batches = serveUpcoming(t)
  const signal = new AbortController().signal
  await upcomingEpisodes(['jk:y@4', 'jk:x@7'].map(request), signal)
  const again = await upcomingEpisodes(['jk:x@7', 'jk:y@4'].map(request), signal)
  assert.equal(batches.length, 1)
  assert.equal(again.get('jk:x@7').episode.number, 'after-jk:x@7')
})

test('stops resolving once the page closes', async t => {
  serveUpcoming(t)
  const controller = new AbortController()
  controller.abort()
  await assert.rejects(upcomingEpisodes([request('jk:z@1')], controller.signal), { name: 'AbortError' })
})

test('a published episode is new after the last one watched', () => {
  const entries = [
    { series: 'jk:1', anime: 'jk:a', slug: 'a', title: 'A', cover: '', following: true, continue: false, watched: '9', updated: 1 },
    { series: 'jk:2', anime: 'jk:b', slug: 'b', title: 'B', cover: '', following: false, continue: true, watched: '3', updated: 1 },
    { series: '3cat:5', anime: '3cat:5', slug: '', title: 'C', cover: '', following: true, continue: false, updated: 1 },
  ]
  const followed = followedBySlug(entries)
  assert.deepEqual([...followed.keys()], ['a'], 'only followed series with a JKAnime slug')
  assert.equal(followedBySlug(undefined).size, 0)
  const entry = followed.get('a')
  assert.equal(isNewEpisode(entry, '10'), true)
  assert.equal(isNewEpisode(entry, '9.5'), true)
  assert.equal(isNewEpisode(entry, '9'), false)
  assert.equal(isNewEpisode(entry, undefined), false)
  assert.equal(isNewEpisode({ ...entry, watched: undefined }, '1'), false)
})

const pause = () => new Promise(resolve => setTimeout(resolve, 10))
const one = async () => ({ series: '42', anime: 'jk:one', slug: 'one', title: 'One', cover: '' })

/** Records the library requests; a PUT to a held path waits for release(). */
function serveLibrary(t, { held = '', failing = '' } = {}) {
  const sent = []
  let release
  t.mock.method(globalThis, 'fetch', async (url, init = {}) => {
    sent.push([init.method ?? 'GET', url, init.body && JSON.parse(init.body), init.keepalive])
    if (url === failing) return json({ error: 'no' }, 503)
    if (url === held) await new Promise(resolve => { release = resolve })
    return init.method === 'PUT' ? new Response(null, { status: 204 }) : json({ entries: [] })
  })
  return { sent, release: () => release() }
}

function viewingFixture() {
  const index = { series: async () => '42', markCurrentWatched: () => setWatched(one, '5', true) }
  const context = { learn() {}, snapshot: async series => ({ ...await one(), series }) }
  return episodeViewing(index, context, '5', () => {})
}

test('the watched mark leaves only after the last position', async t => {
  const { sent, release } = serveLibrary(t, { held: '/api/library/position' })
  const viewing = viewingFixture()
  viewing.savePosition({ seconds: 600, duration: 1400 })
  const marked = viewing.markWatched()
  await pause()
  assert.deepEqual(sent.map(([method, url]) => method + ' ' + url), ['PUT /api/library/position'], 'the mark waits')
  assert.equal(sent[0][2].seconds, 600)
  assert.equal(sent[0][3], true, 'the position survives a closing window')
  release()
  await marked
  assert.deepEqual(sent.map(([, url, body]) => [url, body.episode]), [['/api/library/position', '5'], ['/api/library/watched', '5']])
})

test('a failed position does not hold the watched mark back', async t => {
  const { sent } = serveLibrary(t, { failing: '/api/library/position' })
  const viewing = viewingFixture()
  viewing.savePosition({ seconds: 600, duration: 1400 })
  await viewing.markWatched()
  assert.deepEqual(sent.map(([, url]) => url), ['/api/library/position', '/api/library/watched'])
})

test('a read waits for the changes requested before it', async t => {
  const { sent, release } = serveLibrary(t, { held: '/api/library/position' })
  const saved = savePosition(one, '3', { seconds: 0, duration: 24 })
  const entries = readLibrary(new AbortController().signal)
  await pause()
  assert.deepEqual(sent.map(([method, url]) => method + ' ' + url), ['PUT /api/library/position'])
  release()
  await saved
  assert.deepEqual(await entries, [])
  assert.deepEqual(sent.map(([method, url]) => method + ' ' + url), ['PUT /api/library/position', 'GET /api/library'])
})

test('a change without its series sends nothing', async t => {
  const { sent } = serveLibrary(t)
  await savePosition(async () => undefined, '3', { seconds: 30, duration: 24 * 60 })
  assert.deepEqual(sent, [])
})

test('a change that does not finish only delays reads briefly', async () => {
  const changes = orderedWrites(20)
  let finish
  const slow = changes.write(() => new Promise(resolve => { finish = resolve }))
  const later = []
  const next = changes.write(async () => later.push('next'))
  await changes.settled()
  assert.deepEqual(later, [], 'later changes keep their order')
  finish()
  await Promise.all([slow, next])
  assert.deepEqual(later, ['next'])
})
