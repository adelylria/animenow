import test from 'node:test'
import assert from 'node:assert/strict'
import vm from 'node:vm'
import { readFileSync } from 'node:fs'
import { createMegaFixture, fixtureURL, sample } from './mega-fixture.mjs'
import { workerScripts } from '../streaming/files.mjs'

const workerDir = new URL('../streaming/', import.meta.url)
const token = '11111111-2222-4333-8444-555555555555'
const origin = 'http://127.0.0.1:1234'
const mediaURL = origin + '/stream/' + token
const owner = { type: 'window', frameType: 'top-level', id: 'principal' }

function worker({ beforeDownload, recover } = {}) {
  const fixture = createMegaFixture()
  const listeners = new Map()
  const globals = {
    URL, URLSearchParams, Headers, Request, Response, ReadableStream, MessageChannel,
    AbortController, AbortSignal, Blob, setTimeout, clearTimeout, queueMicrotask,
    Uint8Array, ArrayBuffer, DataView, crypto,
    location: new URL(origin + '/sw.js'), isSecureContext: true,
    clients: { get: async () => ({ postMessage: recover }) },
    addEventListener: (type, fn) => listeners.set(type, fn),
    async fetch(input, init) {
      init.signal.throwIfAborted()
      if (input.includes('fixture.userstorage')) await beforeDownload?.(init.signal)
      const response = fixture.fulfill({ url: input, method: init.method || 'GET', postData: init.body })
      assert.ok(response, 'The fixture must handle every outbound network request')
      return new Response(Buffer.from(response.body, 'base64'), { status: response.responseCode })
    },
  }
  const context = vm.createContext(globals)
  globals.self = globals
  globals.importScripts = (...paths) => {
    for (const path of paths) {
      const source = new URL(path.replace(/^\//, ''), workerDir)
      vm.runInContext(readFileSync(source, 'utf8'), context, { filename: source.href })
    }
  }
  globals.importScripts(...workerScripts)
  return {
    fixture,
    async open() {
      let registration, reply
      listeners.get('message')({
        origin, source: owner, data: { type: 'stream-open', token, publicURL: fixtureURL },
        ports: [{ postMessage: value => { reply = value }, close() {} }],
        waitUntil: promise => { registration = promise },
      })
      await registration
      assert.equal(reply?.size, sample.length, reply?.error)
      assert.equal(reply?.name, 'Patrón de prueba.mp4')
    },
    close() {
      listeners.get('message')({ origin, source: owner, data: { type: 'stream-close', token } })
    },
    async request(range, method = 'GET', signal, clientId = owner.id) {
      let result
      const request = new Request(mediaURL, { method, signal, headers: range ? { Range: range } : {} })
      listeners.get('fetch')({ request, clientId, respondWith: value => { result = value } })
      return result
    },
  }
}

test('HEAD and invalid ranges never request file bytes', async () => {
  const sw = worker()
  await sw.open()
  const head = await sw.request(null, 'HEAD')
  assert.equal(head.status, 200)
  assert.equal(head.headers.get('Content-Length'), String(sample.length))
  assert.equal(head.headers.get('Accept-Ranges'), 'bytes')
  assert.equal(head.headers.get('Content-Type'), 'video/mp4')
  assert.equal((await head.arrayBuffer()).byteLength, 0)
  for (const range of ['bytes=' + sample.length + '-', 'bytes=-0', 'bytes=100-2', 'bytes=1-2,4-8', 'bytes=-']) {
    const response = await sw.request(range)
    assert.equal(response.status, 416)
    assert.equal(response.headers.get('Content-Range'), 'bytes */' + sample.length)
    assert.equal(response.headers.get('Content-Length'), '0')
  }
  assert.equal((await sw.request(null, 'POST')).status, 405)
  assert.deepEqual(sw.fixture.requests, [])
})

test('206 suffix, clipped, open, zero and unaligned ranges decrypt to exact sample bytes', async () => {
  const sw = worker()
  await sw.open()
  for (const [range, first, last] of [
    ['bytes=0-0', 0, 0], ['bytes=91-193', 91, 193], ['bytes=-37', sample.length - 37, sample.length - 1],
    ['bytes=1000000-', 1000000, sample.length - 1], ['bytes=1000001-999999999999999999999999', 1000001, sample.length - 1],
    ['bytes=-99999999999999999999999', 0, sample.length - 1],
  ]) {
    const response = await sw.request(range)
    assert.equal(response.status, 206)
    assert.equal(response.headers.get('Content-Range'), 'bytes ' + first + '-' + last + '/' + sample.length)
    assert.equal(response.headers.get('Content-Length'), String(last - first + 1))
    assert.deepEqual(Buffer.from(await response.arrayBuffer()), sample.subarray(first, last + 1))
  }
  assert.deepEqual(sw.fixture.requests[0], { start: 0, end: 1 })
  assert.ok(sw.fixture.requests.every(r => r.end - r.start + 1 <= (1 << 20) + 15))
  const full = await sw.request(null)
  assert.equal(full.status, 200)
  assert.equal(full.headers.get('Content-Range'), null)
  assert.deepEqual(Buffer.from(await full.arrayBuffer()), sample)
})

for (const mode of ['seek', 'close', 'cancel', 'abort']) {
  test(mode + ' aborts the active SDK fetch', async () => {
    const started = Promise.withResolvers()
    let first = true
    const sw = worker({
      beforeDownload(signal) {
        if (!first) return
        first = false
        started.resolve(signal)
        return new Promise((_, reject) => signal.addEventListener('abort', () => reject(signal.reason), { once: true }))
      },
    })
    await sw.open()
    const abort = new AbortController()
    const ongoing = await sw.request('bytes=0-', 'GET', abort.signal)
    const reader = ongoing.body.getReader()
    const pending = reader.read()
    const upstream = await started.promise
    if (mode === 'cancel') {
      await reader.cancel()
      assert.equal((await pending).done, true)
    } else {
      const rejected = assert.rejects(pending, { name: 'AbortError' })
      if (mode === 'seek') {
        const seek = await sw.request('bytes=900099-900999')
        assert.deepEqual(Buffer.from(await seek.arrayBuffer()), sample.subarray(900099, 901000))
        assert.deepEqual(sw.fixture.requests, [{ start: 900096, end: 900999 }])
      } else if (mode === 'close') sw.close()
      else abort.abort()
      await rejected
    }
    assert.ok(upstream.aborted)
  })
}

test('worker restart restores the file from its owning window', async () => {
  const sw = worker({ recover(message, ports) {
    assert.deepEqual({ ...message }, { type: 'stream-recover', token })
    ports[0].postMessage({ publicURL: fixtureURL })
    ports[0].close()
  } })
  const response = await sw.request('bytes=11-53')
  assert.deepEqual(Buffer.from(await response.arrayBuffer()), sample.subarray(11, 54))
  assert.equal((await sw.request('bytes=11-53', 'GET', undefined, 'other-window')).status, 410)
})
