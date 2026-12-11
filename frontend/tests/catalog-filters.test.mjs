import assert from 'node:assert/strict'
import { test } from 'node:test'
import './support/typescript.mjs'

const {
  demographicChoices, genreChoices, listingFilter, narrows, readFilter, seasonChoices, sortChoices, sortName,
  statusChoices, writeFilter, yearChoices,
} = await import('../src/catalog/filters.ts')
const { readRoute, routeHash } = await import('../src/catalog/routes.ts')

test('reads only the filter values the directory offers', () => {
  assert.equal(readFilter(new URLSearchParams()), undefined)
  assert.deepEqual(readFilter(new URLSearchParams('format=ova&genre=slice-of-life&year=2004')),
    { format: 'ova', genre: 'slice-of-life', year: '2004' })
  assert.deepEqual(readFilter(new URLSearchParams('season=winter&status=upcoming&demographic=josei&sort=rated')),
    { sort: 'rated', demographic: 'josei', status: 'upcoming', season: 'winter' })
  const next = String(new Date().getFullYear() + 1)
  assert.deepEqual(readFilter(new URLSearchParams('year=' + next)), { year: next })
  for (const query of ['format=TV', 'format=music', 'genre=hentai', 'genre=constructor', 'genre=__proto__',
    'genre=shounen', 'demographic=action', 'demographic=toString', 'status=tba', 'status=current,finished',
    'season=autumn', 'sort=title', 'sort=-startDate', 'year=1959', 'year=' + (Number(next) + 1), 'year=02004',
    'year=2004.0']) {
    assert.equal(readFilter(new URLSearchParams(query)), undefined, query)
  }
})

test('writes a filter in a fixed order', () => {
  const params = new URLSearchParams({ page: '1' })
  writeFilter(params, { season: 'fall', year: '2020', status: 'current', genre: 'mecha', demographic: 'seinen', format: 'tv', sort: 'popular' })
  assert.equal(String(params), 'page=1&sort=popular&format=tv&genre=mecha&demographic=seinen&status=current&year=2020&season=fall')
  writeFilter(params, undefined)
  assert.equal(String(params), 'page=1&sort=popular&format=tv&genre=mecha&demographic=seinen&status=current&year=2020&season=fall')
})

test('routes keep the filter between the query and the page', () => {
  const hash = routeHash({ query: 'mecha', page: 2, filter: { year: '2020', format: 'tv', sort: 'recent' } })
  assert.equal(hash, '#/catalogo?q=mecha&sort=recent&format=tv&year=2020&p=2')
  assert.deepEqual(readRoute(hash).filter, { sort: 'recent', format: 'tv', year: '2020' })
  const anime = routeHash({ ...readRoute(hash), id: '42' })
  assert.equal(anime, '#/anime/42?q=mecha&sort=recent&format=tv&year=2020&p=2', 'an anime opened from a filtered list can go back to it')
  assert.equal(readRoute('#/catalogo?genre=unknown').filter, undefined)
})

test('browsing already lists the latest premieres first', () => {
  assert.equal(routeHash({ query: '', page: 1, filter: { sort: 'recent', format: 'movie' } }), '#/catalogo?format=movie')
  assert.equal(routeHash({ query: '  ', page: 1, filter: { sort: 'recent' } }), '#/catalogo?q=++')
  assert.deepEqual(readRoute('#/catalogo?sort=recent&status=current').filter, { status: 'current' })
  assert.equal(readRoute('#/catalogo?sort=recent').filter, undefined)
  assert.deepEqual(readRoute('#/catalogo?sort=oldest').filter, { sort: 'oldest' })
  const kept = { sort: 'recent', genre: 'drama' }
  assert.equal(listingFilter('drama', kept), kept, 'a search can ask for the newest first')
  assert.equal(listingFilter('', undefined), undefined)
})

test('an order alone does not narrow the directory', () => {
  assert.equal(narrows(undefined), false)
  assert.equal(narrows({ sort: 'popular' }), false)
  for (const filter of [{ format: 'tv' }, { genre: 'drama' }, { demographic: 'kids' }, { status: 'finished' }, { year: '2001' }, { season: 'summer' }]) {
    assert.equal(narrows({ sort: 'rated', ...filter }), true, JSON.stringify(filter))
  }
})

test('offers the orders a listing does not already use', () => {
  assert.deepEqual(sortChoices(false).map(([sort]) => sort), ['oldest', 'popular', 'rated'])
  assert.deepEqual(sortChoices(true).map(([sort]) => sort), ['recent', 'oldest', 'popular', 'rated'])
  assert.equal(sortName('recent'), 'Más recientes')
  assert.equal(sortName('unknown'), '')
})

test('offers every genre once, the audiences apart and the years newest first', () => {
  const slugs = genreChoices().map(([slug]) => slug)
  assert.equal(new Set(slugs).size, slugs.length)
  assert.ok(slugs.includes('slice-of-life') && slugs.includes('time-travel'))
  const names = genreChoices().map(([, name]) => name)
  assert.deepEqual(names, [...names].sort((a, b) => a.localeCompare(b, 'es')), 'genres follow the alphabet')
  const audiences = demographicChoices().map(([slug]) => slug)
  assert.deepEqual(audiences, ['shounen', 'shoujo', 'seinen', 'josei', 'kids'])
  assert.ok(audiences.every(audience => !slugs.includes(audience)), 'an audience is not a genre')
  assert.deepEqual(statusChoices().map(([status]) => status), ['current', 'finished', 'upcoming'])
  assert.deepEqual(seasonChoices().map(([, name]) => name), ['Invierno', 'Primavera', 'Verano', 'Otoño'])
  const years = yearChoices()
  assert.equal(years[0], String(new Date().getFullYear() + 1))
  assert.equal(years.at(-1), '1960')
})

test('each section page has its own route', () => {
  for (const section of ['inicio', 'mi-lista', 'horario', 'ajustes']) {
    assert.deepEqual(readRoute('#/' + section), { query: '', page: 1, section })
    assert.equal(routeHash({ query: '', page: 1, section }), '#/' + section)
  }
  assert.equal(readRoute('#/mi-lista-antigua').section, undefined, 'an unknown page opens the directory')
})
