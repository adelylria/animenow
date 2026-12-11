import assert from 'node:assert/strict'
import { test } from 'node:test'
import './support/typescript.mjs'

const observers = []
globalThis.IntersectionObserver = class {
  constructor(callback) {
    this.callback = callback
    observers.push(this)
  }
  observe() {}
  disconnect() {}
}
globalThis.document = { hidden: false, addEventListener() {} }

const { loadPublishedCounts } = await import('../src/catalog/published-counts.ts')

const complete = (count, stale) => ({ count, status: 'complete', ...(stale ? { stale } : {}) })
const unknown = { count: 0, status: 'unknown' }

function card(id) {
  return { id, item: { id }, shown: undefined, display(value) { this.shown = value } }
}

/** Lets the batch under way read its response. */
async function settle() {
  for (let i = 0; i < 10; i++) await new Promise(resolve => setImmediate(resolve))
}

/** Answers each batch with the given counts, or holds it until released. */
function servePublished(t, counts, { hold = false } = {}) {
  const batches = []
  t.mock.method(globalThis, 'fetch', async (url, { signal }) => {
    const ids = new URL(url, 'http://127.0.0.1').searchParams.get('ids').split(',')
    const batch = { ids, signal }
    batches.push(batch)
    if (hold) await new Promise(resolve => { batch.release = resolve })
    const rows = Object.fromEntries(ids.filter(id => counts[id]).map(id => [id, counts[id]]))
    return new Response(JSON.stringify(rows), { headers: { 'Content-Type': 'application/json' } })
  })
  return batches
}

function start(t, cards, listed) {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: 1_000_000 })
  const lifetime = new AbortController()
  t.after(() => lifetime.abort())
  loadPublishedCounts(cards, lifetime.signal, listed)
  const observer = observers.at(-1)
  return (shown, hidden = []) => observer.callback([
    ...shown.map(card => ({ target: card.item, isIntersecting: true })),
    ...hidden.map(card => ({ target: card.item, isIntersecting: false })),
  ])
}

async function nextTurn(t, ms = 120) {
  t.mock.timers.tick(ms)
  await settle()
}

test('listed counts show at once and only stale or missing ones are read, the screen first', async t => {
  const [fresh, stale, unseen, below, belowStale] = ['101', '102', '103', '104', '105'].map(card)
  const batches = servePublished(t, { 102: complete(8), 103: complete(0), 105: complete(3) })
  const show = start(t, [fresh, stale, unseen, below, belowStale], {
    101: complete(12), 102: complete(7, true), 105: complete(3, true),
  })
  assert.deepEqual([fresh.shown, stale.shown, unseen.shown, belowStale.shown], [complete(12), complete(7), undefined, complete(3)])

  show([fresh, stale, unseen])
  await nextTurn(t)
  assert.deepEqual(batches.map(batch => batch.ids), [['102', '103']])
  assert.deepEqual([stale.shown, unseen.shown], [complete(8), complete(0)])

  // The rest of the page is read ahead of a scroll while the list is on screen.
  await nextTurn(t)
  assert.deepEqual(batches.map(batch => batch.ids), [['102', '103'], ['104', '105']])
  assert.deepEqual([below.shown, belowStale.shown], [unknown, complete(3)])

  // A failed card is read again after a pause; confirmed ones are not.
  await nextTurn(t, 1_000)
  assert.equal(batches.length, 2)
  await nextTurn(t, 1_000)
  assert.deepEqual(batches.at(-1).ids, ['104'])
})

test('a stale count stays on its card while it cannot be confirmed', async t => {
  const series = card('201')
  const counts = {}
  const batches = servePublished(t, counts)
  const show = start(t, [series], { 201: complete(7, true) })
  show([series])
  await nextTurn(t)
  assert.equal(batches.length, 1)
  assert.deepEqual(series.shown, complete(7))
  counts[201] = complete(8)
  await nextTurn(t, 2_000)
  assert.equal(batches.length, 2)
  assert.deepEqual(series.shown, complete(8))
})

test('nothing is read while the list is off screen, and leaving it stops the batch', async t => {
  const [first, second, third] = ['301', '302', '303'].map(card)
  const batches = servePublished(t, { 301: complete(1), 302: complete(2), 303: complete(3) }, { hold: true })
  const show = start(t, [first, second, third])
  await nextTurn(t, 1_000)
  assert.equal(batches.length, 0)

  show([first, second])
  await nextTurn(t)
  assert.deepEqual(batches[0].ids, ['301', '302'])
  // Scrolling the batch's cards away keeps it while the list stays on screen.
  show([third], [first, second])
  assert.equal(batches[0].signal.aborted, false)
  batches[0].release()
  await settle()
  assert.deepEqual([first.shown, second.shown], [complete(1), complete(2)])

  await nextTurn(t)
  assert.deepEqual(batches[1].ids, ['303'])
  show([], [third])
  assert.equal(batches[1].signal.aborted, true)
  batches[1].release()
  await settle()
  assert.equal(third.shown, undefined)
  await nextTurn(t, 5_000)
  assert.equal(batches.length, 2)
})
