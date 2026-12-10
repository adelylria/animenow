import assert from 'node:assert/strict'
import { test } from 'node:test'
import './support/typescript.mjs'

const { genreChoices, readFilter, writeFilter, yearChoices } = await import('../src/catalog/filters.ts')
const { readRoute, routeHash } = await import('../src/catalog/routes.ts')

test('reads only the filter values the directory offers', () => {
  assert.equal(readFilter(new URLSearchParams()), undefined)
  assert.deepEqual(readFilter(new URLSearchParams('format=ova&genre=slice-of-life&year=2004')),
    { format: 'ova', genre: 'slice-of-life', year: '2004' })
  const next = String(new Date().getFullYear() + 1)
  assert.deepEqual(readFilter(new URLSearchParams('year=' + next)), { year: next })
  for (const query of ['format=TV', 'format=music', 'genre=hentai', 'genre=constructor', 'genre=__proto__',
    'year=1959', 'year=' + (Number(next) + 1), 'year=02004', 'year=2004.0']) {
    assert.equal(readFilter(new URLSearchParams(query)), undefined, query)
  }
})

test('writes a filter in a fixed order', () => {
  const params = new URLSearchParams({ page: '1' })
  writeFilter(params, { year: '2020', genre: 'mecha', format: 'tv' })
  assert.equal(String(params), 'page=1&format=tv&genre=mecha&year=2020')
  writeFilter(params, undefined)
  assert.equal(String(params), 'page=1&format=tv&genre=mecha&year=2020')
})

test('routes keep the filter between the query and the page', () => {
  const hash = routeHash({ query: 'mecha', page: 2, filter: { year: '2020', format: 'tv' } })
  assert.equal(hash, '#/catalogo?q=mecha&format=tv&year=2020&p=2')
  assert.deepEqual(readRoute(hash).filter, { format: 'tv', year: '2020' })
  const anime = routeHash({ ...readRoute(hash), id: '42' })
  assert.equal(anime, '#/anime/42?q=mecha&format=tv&year=2020&p=2', 'an anime opened from a filtered list can go back to it')
  assert.equal(readRoute('#/catalogo?genre=unknown').filter, undefined)
})

test('each section page has its own route', () => {
  for (const section of ['inicio', 'mi-lista', 'horario', 'ajustes']) {
    assert.deepEqual(readRoute('#/' + section), { query: '', page: 1, section })
    assert.equal(routeHash({ query: '', page: 1, section }), '#/' + section)
  }
  assert.equal(readRoute('#/mi-lista-antigua').section, undefined, 'an unknown page opens the directory')
})

test('offers every genre once and the years newest first', () => {
  const slugs = genreChoices().map(([slug]) => slug)
  assert.equal(new Set(slugs).size, slugs.length)
  assert.ok(slugs.includes('slice-of-life'))
  const years = yearChoices()
  assert.equal(years[0], String(new Date().getFullYear() + 1))
  assert.equal(years.at(-1), '1960')
})
