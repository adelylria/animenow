import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, readFile, realpath, rm } from 'node:fs/promises'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { basename, dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createMegaFixture, fixtureURL } from './mega-fixture.mjs'

// Exercise the compiled UI, worker and native decoder together, entirely on loopback.
const assets = fileURLToPath(new URL('../dist/', import.meta.url))
const fixture = createMegaFixture()
const requests = []
const pages = []
const indexedLookups = []
let loading = 0
let peak = 0
const opened = []
const paths = new Set()
const official = 'https://www.3cat.cat/tv3/sx3/programa/video/1000000/'
const youtube = 'https://www.youtube.com/watch?v=fixture_123'
const anime = { id: '18', title: 'Serie de prueba', format: 'TV', startDate: '', description: '', cover: '' }
const episode = { id: '100', number: '1', season: '1', kind: 'regular', airDate: '', title: 'Primero' }
const editions = [
  { id: 'ca', provider: '3cat', group: '', audio: 'ca', language: '', host: { kind: 'external', url: official } },
  { id: 'ja', provider: 'jkanime', group: '', audio: 'ja', language: 'es', host: { kind: 'mega', url: fixtureURL } },
  { id: 'ja-ca', provider: 'fansubscat', group: 'Prueba', audio: 'ja', language: 'ca', host: { kind: 'iframe', url: 'https://anime.fansubs.cat/embed/1234' } },
  { id: 'es', provider: 'Pokémon España', group: '', audio: 'es', language: 'es', host: { kind: 'external', url: youtube } },
  { id: 'en', provider: 'unlisted', group: '', audio: 'ja', language: 'en', host: { kind: 'mega', url: fixtureURL } },
  { id: 'unknown', provider: 'unlisted', group: '', audio: '', language: 'es', host: { kind: 'mega', url: fixtureURL } },
].map(edition => ({ ...edition, episode: '1' }))

const sampleQuery = '?e=sample&t=' + 'a'.repeat(32)
const jkPlayers = [
  { name: 'Desu', kind: 'jk-desu', url: 'https://jkanime.net/jkplayer/um' + sampleQuery + '&op=MQ==' },
  { name: 'Magi', kind: 'jk-magi', url: 'https://jkanime.net/jkplayer/umv' + sampleQuery },
]
const jkCopies = jkPlayers.map(({ kind, url }) => ({ ...editions[1], id: kind, host: { kind, url } }))
const secondDesu = { ...jkCopies[0], id: 'jk-desu-2', episode: '2' }
const unsupportedCopy = { ...editions[1], id: 'unsupported', host: { kind: 'jk-other', url: 'https://example.invalid/embed/test' } }
const moreEpisodes = Array.from({ length: 13 }, (_, index) => {
  const episode = String(index + 2)
  return { ...editions[1], id: 'ja-' + episode, episode }
})
const retiredEpisode = { ...editions[1], id: 'expired', episode: '15' }
const bookmarked = {
  ...editions[2], id: 'direct-99', episode: '99', episodeTitle: 'Fuera del primer bloque',
  host: { kind: 'iframe', url: 'https://anime.fansubs.cat/embed/2399' },
}
const indexedSpecial = { ...jkCopies[0], id: 'special-desu', episode: '16.5' }

function listed(edition) {
  return { ...edition, host: { kind: edition.host.kind } }
}

async function exercise(jkPlayers) {
  const $ = selector => document.querySelector(selector)
  const errors = []
  window.addEventListener('error', event => { errors.push(event.message) })
  async function until(fn) {
    for (let i = 0; i < 180; i++) {
      if (fn()) return
      await new Promise(resolve => setTimeout(resolve, 75))
    }
    throw new Error('No se cumplió ' + fn.toString() + ': ' + errors.join(', ') + ' ' + document.querySelector('#playback').innerText)
  }
  function check(condition, message) { if (!condition) throw new Error(message) }
  const sub = '.edition-group[data-group=sub]'
  const dub = '.edition-group[data-group=dub]'
  const episodeLink = (group, number) => $(group + ' [data-episode="' + number + '"] a')
  const sources = () => [...document.querySelectorAll('#watch-options .edition-action')]
  const option = selector => $('#watch-options .edition-action' + selector)
  const rail = '#watch-episodes'
  const pageFor = id => $('#playback-pages button[data-provider="' + id + '"]')
  const indexCard = number => $('#episode-index .index-card[data-episode="' + number + '"]')
  await until(() => pageFor('3cat')?.textContent.includes('Reintentar'))
  await until(() => $('#playback-status').textContent.includes('Algunas fuentes') && !$('#launch'))
  await until(() => !!indexCard(1))
  const indexSearch = $('#episode-index .index-search')
  const indexField = indexSearch.querySelector('input')
  check(document.querySelectorAll('#episode-index .index-card').length === 16, 'El índice publica un bloque de dieciséis capítulos')
  $('#episode-index .index-reverse').click()
  await until(() => $('#episode-index .index-card')?.dataset.episode === '99')
  check(!indexCard(1) && !!indexCard('16.5'), 'El índice invierte los registros reales e incluye las fracciones')
  indexField.value = '77'
  indexSearch.requestSubmit()
  await until(() => $('#episode-index .index-status').textContent.includes('77'))
  check(!indexCard(77), 'Un hueco en la numeración no genera un capítulo')
  indexField.value = '1'
  indexSearch.requestSubmit()
  await until(() => indexCard(1)?.hasAttribute('data-match'))
  check(document.activeElement === indexCard(1), 'La búsqueda exacta enfoca el capítulo en su rango')
  check(!!episodeLink(dub, 1), 'Una fuente parcialmente disponible conserva el acceso al episodio')
  pageFor('3cat').click()
  await until(() => $('#playback-results').getAttribute('aria-busy') === 'false' && !$('#playback-status').textContent.includes('Algunas fuentes'))
  check(episodeLink(sub, 1)?.textContent.includes('Primero'), 'Título del episodio')
  check(document.querySelectorAll(dub + ' .playback-episode').length === 1, 'Los doblajes comparten episodio')
  check(document.querySelectorAll(sub + ' .playback-episode').length === 12, 'La primera página muestra 12 capítulos')
  $(sub + ' .block-next').click()
  check(!episodeLink(sub, 1) && !!episodeLink(sub, 13) && !!episodeLink(sub, 14), 'El segundo bloque sustituye al primero')
  check(!!episodeLink(dub, 1), 'La paginación de subtítulos es independiente del doblaje')
  $(sub + ' .block-previous').click()
  check(!episodeLink(sub, 13) && !!episodeLink(sub, 1), 'Anterior recupera el primer bloque')
  check(!performance.getEntriesByType('resource').some(e => new URL(e.name).pathname.endsWith('/playback')),
    'Abrir y paginar la ficha no resuelve copias individuales')
  episodeLink(dub, 1).click()
  await until(() => sources().length === 2)
  check(sources().every(source => ['ca','es'].includes(source.dataset.audio)), 'Los doblajes solo ofrecen audio español o catalán')
  check(!$('iframe,video'), 'Una fuente externa espera un gesto de apertura')
  option('[data-audio=ca]').click()
  await until(() => $('#playback-feedback').textContent.includes('navegador'))
  const youtube = option('[data-audio=es]')
  check(/YouTube|Pokémon España/i.test(youtube.textContent), 'La edición española identifica el destino oficial')
  youtube.click()
  await until(() => youtube.getAttribute('aria-busy') !== 'true')
  $('#back-to-detail').click()
  await until(() => !$('#detail').hidden && !!episodeLink(sub, 1))
  episodeLink(sub, 1).click()
  await until(() => $('#playback-player iframe')?.src === jkPlayers[0].url)
  check(sources().length === 4 && sources().every(source => source.dataset.audio === 'ja'), 'Cuatro fuentes japonesas y ninguna edición duplicada')
  check(!option('[data-kind=jk-other]') && !!option('[data-language=ca]') && !!option('[data-language=es]'), 'Subtítulos admitidos y servidores reconocidos')
  for (const { name, kind, url } of jkPlayers) {
    const action = option('[data-kind="' + kind + '"][data-provider=jkanime][data-audio=ja][data-language=es]')
    check(action?.textContent.includes(name), 'Nombre de ' + name + ' en su edición japonesa')
    if ($('#playback-player iframe')?.src !== url) action.click()
    await until(() => $('#playback-player iframe')?.src === url)
    const frame = $('#playback-player iframe')
    check(frame.title === 'Episodio 1 · Japonés · subtítulos en español · ' + name,
      'El reproductor identifica la edición seleccionada de ' + name)
    const sandbox = [...frame.sandbox]
    check(frame.hasAttribute('sandbox') && sandbox.includes('allow-scripts') &&
      !sandbox.some(permission => /^(?:allow-popups|allow-top-navigation|allow-downloads)/.test(permission)),
      'El iframe de ' + name + ' restringe aperturas, navegación principal y descargas')
    $('.player-head button').click()
    check(!frame.isConnected && document.activeElement === action, 'Cerrar ' + name + ' devuelve el foco a su edición')
  }
  const iframe = option('[data-kind=iframe]')
  iframe.click()
  await until(() => $('#playback-feedback').textContent.includes('No se pudo comprobar'))
  check(iframe.isConnected, 'Un fallo temporal conserva la opción para reintentar')
  iframe.click()
  await until(() => $('#playback-player iframe')?.src === 'https://anime.fansubs.cat/embed/1234')
  const mega = option('[data-kind=mega]')
  mega.click()
  await until(() => $('video') && $('video').readyState >= 2 && $('video').currentTime > 0)
  const video = $('video')
  check(video.videoWidth === 480 && video.videoHeight === 270, 'El decodificador recibió el MP4')
  pageFor('jkanime').click()
  await until(() => pageFor('jkanime').textContent.includes('Reintentar'))
  pageFor('jkanime').click()
  await until(() => !pageFor('jkanime').getClientRects().length)
  $(rail + ' .block-next').click()
  check(!episodeLink(rail, 1) && !!episodeLink(rail, 13) && !!episodeLink(rail, 14), 'El segundo bloque conserva los capítulos que ya tenía')
  check(video === $('video') && mega.isConnected, 'Paginar conserva el reproductor y los botones de fuente')
  check(sources().length === 4, 'No hay ediciones duplicadas entre páginas')
  video.currentTime = 17
  await until(() => !video.seeking && video.currentTime >= 17)
  $('.player-head button').click()
  check(!$('video') && !video.getAttribute('src') && document.activeElement === mega, 'El cierre desconecta el vídeo y restaura el foco')
  mega.click()
  await until(() => !!$('video'))
  const firstVideo = $('video')
  $(rail + ' .block-previous').click()
  episodeLink(rail, 2).click()
  await until(() => option('[data-kind=mega]')?.getAttribute('aria-pressed') === 'true' &&
    $('video') && $('video') !== firstVideo)
  check(!firstVideo.getAttribute('src') && !!option('[data-kind=jk-desu]'), 'Cambiar de capítulo libera el vídeo anterior y conserva MEGA entre las fuentes disponibles')
  $(rail + ' .block-next').click()
  $(rail + ' .block-next').click()
  check(!!episodeLink(rail, 15), 'Los capítulos de una página remota posterior quedan accesibles en su bloque')
  episodeLink(rail, 15).click()
  await until(() => $('#playback-feedback').textContent.includes('Esta opción de reproducción ya no está disponible.') &&
    !episodeLink(rail, 15) && !$('video') && !option('[data-kind=mega]'))
  check(!option('[data-audio=es]'), 'Una edición retirada no cambia al doblaje')
  location.hash = '#/anime/24'
  await until(() => $('#playback-status')?.textContent.includes('No se han encontrado'))
  check(!$('#playback-results .playback-episode') && !$('video'), 'Sin datos heredados de la ficha anterior')
  check(!document.querySelector('[data-id="special"] button'), 'Las guías de metadatos conservan su numeración independiente')
  const cursors = () => performance.getEntriesByType('resource').map(e => new URL(e.name))
    .filter(u => u.pathname.endsWith('/playback/list') && u.searchParams.has('cursor')).length
  const initialCursors = cursors()
  location.hash = '#/anime/18/episodio/99/sub'
  await until(() => $('#playback-player iframe')?.src === 'https://anime.fansubs.cat/embed/2399')
  check(episodeLink(rail, 99)?.getAttribute('aria-current') === 'page', 'El enlace directo resalta el episodio en su bloque')
  check(cursors() === initialCursors, 'Un enlace directo no recorre páginas para encontrar el episodio')
  location.hash = '#/anime/18/episodio/20/indice'
  await until(() => $('#watch-index [data-episode="20"][aria-current="page"]') && option('[data-audio=ca]'))
  check(sources().length === 1 && !$('iframe,video'), 'Una ficha indexada con solo doblaje acepta su fuente externa y espera el clic')
  $('#watch-index [data-episode="16.5"]').click()
  await until(() => $('#playback-player iframe')?.title.includes('16.5') && $('#watch-index-status button'))
  const firstIndexedPlayer = $('#playback-player iframe')
  $('#watch-index-status button').click()
  await until(() => $('#watch-versions [data-group=dub]'))
  check($('#playback-player iframe') === firstIndexedPlayer, 'Reintentar una consulta parcial añade el doblaje manteniendo el reproductor actual')
  check(sources().every(source => source.dataset.audio === 'ja'), 'El índice presenta primero el grupo subtitulado disponible')
  $('#watch-versions [data-group=dub]').click()
  await until(() => sources().length === 1 && option('[data-audio=ca]') && !$('iframe,video'))
  check($('#watch-versions [data-group=dub]').getAttribute('aria-pressed') === 'true',
    'Cambiar al doblaje desde el índice abandona la copia japonesa y espera para abrir el reproductor oficial')
  return { seek: 17 }
}

const report = Promise.withResolvers()
async function body(req) {
  const parts = []
  for await (const chunk of req) parts.push(chunk)
  return Buffer.concat(parts).toString('utf8')
}

const server = createServer(async (req, res) => {
  const url = new URL(req.url, 'http://127.0.0.1')
  res.setHeader('Cache-Control', 'no-store')
  paths.add(url.pathname)
  const send = (type, content) => { res.setHeader('content-type', type); res.end(content) }
  const json = value => send('application/json', JSON.stringify(value))
  try {
    if (url.pathname === '/report') { report.resolve(JSON.parse(await body(req))); return json({}) }
    if (url.pathname === '/test.mjs') {
      return send('text/javascript', '(' + exercise.toString() + ')(' + JSON.stringify(jkPlayers) + ').catch(e=>({error:e.message})).then(x=>fetch("/report",{method:"POST",body:JSON.stringify(x)}))')
    }
    if (url.pathname === '/fixture.js') {
      return send('text/javascript', `const nativeFetch = fetch.bind(self)
        self.fetch = (input, init) => new URL(input).protocol === 'https:'
          ? nativeFetch('/wire', {method:'POST', body:JSON.stringify({url:input,method:init.method,postData:init.body}), signal:init.signal})
          : nativeFetch(input, init)`)
    }
    if (url.pathname === '/wire') {
      const request = JSON.parse(await body(req))
      const response = fixture.fulfill({ ...request, method: request.method || 'GET' })
      if (!response) throw new Error('Petición de prueba inesperada')
      res.writeHead(response.responseCode, Object.fromEntries(response.responseHeaders.map(h => [h.name, h.value])))
      return res.end(Buffer.from(response.body, 'base64'))
    }
    if (url.pathname === '/api/anime/18' || url.pathname === '/api/anime/24') return json({ ...anime, id: url.pathname.split('/').pop() })
    if (url.pathname.endsWith('/episode-index')) {
      const chapters = url.pathname.includes('/18/') ? [
        ...Array.from({ length: 16 }, (_, i) => String(i + 1)), '16.5', '20', '99',
      ] : []
      const pageSize = 16
      const number = url.searchParams.get('number')
      const index = chapters.indexOf(number)
      const page = number ? index < 0 ? 0 : Math.floor(index / pageSize) + 1 : Number(url.searchParams.get('page') || 1)
      const rows = number ? chapters.filter(n => n === number) : chapters.slice((page - 1) * pageSize, page * pageSize)
      return json({ page, pages: Math.ceil(chapters.length / pageSize), pageSize, total: chapters.length,
        latest: chapters.at(-1) ?? '', episodes: rows.map(n => ({ number: n })) })
    }
    if (url.pathname.endsWith('/sources')) return json({ sources: [] })
    if (url.pathname.endsWith('/episodes')) return json({ episodes: [episode, { ...episode, id: 'special', kind: 'special' }], page: 1, total: 2 })
    if (url.pathname.endsWith('/playback/open')) { opened.push(JSON.parse(await body(req)).url); return json({}) }
    if (url.pathname.endsWith('/playback/list')) {
      if (url.searchParams.has('episode')) {
        const number = url.searchParams.get('episode')
        indexedLookups.push(number)
        const dub = { ...editions[0], id: 'dub-' + number, episode: number }
        if (number === '16.5' && indexedLookups.filter(n => n === number).length === 1) {
          return json({ editions: [listed(indexedSpecial)], partial: true })
        }
        return json({ editions: (number === '16.5' ? [indexedSpecial, dub] : number === '20' ? [dub] : []).map(listed) })
      }
      const provider = url.searchParams.get('provider')
      const cursor = url.searchParams.get('cursor') ?? ''
      pages.push([url.pathname, provider, cursor])
      peak = Math.max(peak, ++loading)
      await new Promise(resolve => setTimeout(resolve, 45))
      loading--
      if (url.pathname.startsWith('/api/anime/24')) return json({ editions: [] })
      if (provider === '3cat' && pages.filter(p => p[1] === '3cat').length === 1) {
        return json({ editions: [listed(editions[0])], next: 'unverified', partial: true })
      }
      if (provider === 'jkanime' && cursor === 'more' && pages.filter(p => p[1] === provider && p[2] === cursor).length === 1) {
        res.statusCode = 503
        return json({ error: 'Fuente temporalmente no disponible' })
      }
      if (provider === 'jkanime') {
        return cursor ? json({ editions: [listed(editions[1]), listed(retiredEpisode)] })
          : json({ editions: [{ ...editions[1], episodeTitle: 'Primero' }, editions[1], ...jkCopies, secondDesu, unsupportedCopy, editions[4], editions[5], ...moreEpisodes].map(listed), next: 'more' })
      }
      if (provider === 'fansubscat' && !cursor) return json({ editions: [], next: 'sparse' })
      const index = { '3cat': 0, fansubscat: 2, pokemon: 3 }[provider]
      return json({ editions: [listed(editions[index])] })
    }
    if (url.pathname.endsWith('/playback')) {
      const number = url.searchParams.get('episode')
      const provider = url.searchParams.get('provider')
      const id = url.searchParams.get('edition')
      requests.push((provider ?? 'all') + '/' + number + '/' + (id ?? 'all'))
      if (number === '99' && ((!provider && !id) || (provider === 'fansubscat' && id === bookmarked.id))) {
        return json({ editions: [bookmarked], unavailable: [] })
      }
      const copy = [...jkCopies, secondDesu, indexedSpecial].find(edition => edition.id === id && edition.provider === provider && edition.episode === number)
      if (copy) return json({ editions: [copy], unavailable: [] })
      if (provider === 'fansubscat' && requests.filter(n => n === 'fansubscat/1/ja-ca').length === 1) return json({ editions: [], unavailable: ['Fansubs.cat'] })
      const index = { '3cat': 0, jkanime: 1, fansubscat: 2, pokemon: 3 }[provider]
      // Even if an upstream reuses an ID, a different track cannot replace the withdrawn selection.
      const selected = number === '1' ? editions[index] : moreEpisodes.find(e => e.id === id && e.episode === number)
      return json({ editions: selected ? [selected] : [{ ...retiredEpisode, audio: 'es' }], unavailable: [] })
    }
    if (url.pathname === '/') {
      const html = await readFile(join(assets, 'index.html'), 'utf8')
      res.setHeader('content-security-policy', "frame-src 'none'")
      return send('text/html', html.replace('</body>', '<script type="module" src="/test.mjs"></script></body>'))
    }
    if (url.pathname === '/sw.js') return send('text/javascript', "importScripts('/fixture.js')\n" + await readFile(join(assets, 'sw.js'), 'utf8'))
    const path = resolve(assets, '.' + url.pathname)
    if (relative(assets, path).startsWith('..')) throw new Error('Ruta inválida')
    return send(path.endsWith('.js') ? 'text/javascript' : 'text/css', await readFile(path))
  } catch {
    res.writeHead(404)
    res.end()
  }
})

const temporary = await realpath(tmpdir())
const profile = await mkdtemp(join(temporary, 'animenow-playback-'))
server.listen(0, '127.0.0.1')
await once(server, 'listening')
const executable = process.env.ANIMENOW_BROWSER || 'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'
const browser = spawn(executable, ['--headless', '--disable-gpu', '--disable-background-networking', '--no-first-run',
  '--autoplay-policy=no-user-gesture-required', '--user-data-dir=' + profile,
  'http://127.0.0.1:' + server.address().port + '/#/anime/18'], { windowsHide: true, stdio: 'ignore' })
const exited = once(browser, 'close')
let timeout
try {
  const result = await Promise.race([report.promise, exited.then(() => { throw Error('Se cerró el navegador de prueba.') }),
    new Promise((_, reject) => { timeout = setTimeout(() => reject(Error('Tiempo agotado del navegador. Rutas recibidas: ' + [...paths].join(', '))), 50_000) })])
  assert.ok(!result.error, result.error + '\n' + JSON.stringify({ pages, requests }))
  assert.deepEqual(requests, ['3cat/1/ca', 'pokemon/1/es', 'jkanime/1/jk-desu', 'jkanime/1/jk-magi',
    'fansubscat/1/ja-ca', 'fansubscat/1/ja-ca', 'jkanime/1/ja', 'jkanime/2/ja-2', 'jkanime/15/expired',
    'all/99/all', 'fansubscat/99/direct-99', 'jkanime/16.5/special-desu'])
  assert.deepEqual(indexedLookups, ['20', '16.5', '16.5'], 'La lectura de idiomas se repite solo al reintentar la consulta parcial')
  assert.equal(peak, 2)
  assert.equal(pages.filter(([path, id, cursor]) => path.startsWith('/api/anime/18/') && id === '3cat' && cursor === '').length, 2)
  assert.equal(pages.filter(([path, id, cursor]) => path.startsWith('/api/anime/18/') && id === 'jkanime' && cursor === '').length, 1)
  assert.ok(pages.some(([, id, cursor]) => id === 'fansubscat' && cursor === 'sparse'))
  assert.deepEqual(opened, [official, youtube])
  assert.ok(fixture.requests.length > 0)
  console.log('Reproducción MP4, salto a 17 s, cierre, idiomas, apertura oficial y caché verificados.')
} finally {
  clearTimeout(timeout)
  browser.kill()
  await exited.catch(() => {})
  server.close()
  server.closeAllConnections()
  const target = await realpath(profile)
  assert.equal(dirname(target), temporary)
  assert.ok(basename(target).startsWith('animenow-playback-'))
  await rm(target, { recursive: true, maxRetries: 5, retryDelay: 200 })
}
