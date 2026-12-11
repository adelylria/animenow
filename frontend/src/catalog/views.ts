import { byID, el } from '../shared/dom'
import { poster } from '../shared/poster'
import { formatNumber, t } from '../shared/i18n'
import { formatAndYear, pageSize, type Anime, type CatalogPage, type Synopsis } from './catalog'
import { catalogCard, PublishedStatus } from './card'
import { narrows } from './filters'
import { routeHash, type CatalogRoute } from './routes'

export function showStatus(title: string, label?: string, action?: () => void) {
  const status = byID('catalog-status')
  status.replaceChildren(el('h2', '', title))
  if (label && action) {
    const button = el('button', 'text-action', label)
    button.type = 'button'
    button.addEventListener('click', action)
    status.append(button)
  }
  status.hidden = false
}

function pageLink(label: string, route: CatalogRoute, accessibleLabel: string) {
  const link = el('a', 'page-link', label)
  link.href = routeHash(route)
  link.dataset.nav = ''
  link.setAttribute('aria-label', accessibleLabel)
  return link
}

function renderPagination(route: CatalogRoute, pages: number, hasNext: boolean) {
  const nav = byID('pagination')
  nav.replaceChildren()
  nav.hidden = route.page <= 1 && !hasNext
  if (nav.hidden) return

  const { page } = route
  if (page > 1) nav.append(pageLink('←', { ...route, page: page - 1 }, t('Página anterior', 'Pàgina anterior')))
  const visible = new Set([1, page - 1, page, page + 1, pages])
  let last = 0
  const upper = pages > 0 ? pages : page + Number(hasNext)
  for (const number of [...visible].filter(n => n > 0 && n <= upper).sort((a, b) => a - b)) {
    if (number - last > 1) {
      const gap = el('span', 'page-gap', '…')
      gap.setAttribute('aria-hidden', 'true')
      nav.append(gap)
    }
    const link = pageLink(String(number), { ...route, page: number }, t('Página ', 'Pàgina ') + number)
    if (number === page) link.setAttribute('aria-current', 'page')
    nav.append(link)
    last = number
  }
  if (hasNext) nav.append(pageLink('→', { ...route, page: page + 1 }, t('Página siguiente', 'Pàgina següent')))
}

function renderOfficialResults(entries: Anime[], route: CatalogRoute) {
  const cards = entries.map((anime, index) => {
    const card = catalogCard(anime, route, index)
    const count = anime.episodeCount ?? 0
    const known = anime.episodeCount !== undefined && Number.isSafeInteger(count) && count >= 0
    card.display({ count, status: known ? PublishedStatus.Complete : PublishedStatus.Unknown })
    return card.item
  })
  byID('official-catalog-grid').replaceChildren(...cards)
  byID('official-catalog').hidden = cards.length === 0
  return cards.length > 0
}

interface EmptyActions {
  clearSearch(): void
  clearFilters(): void
}

function showEmpty(route: CatalogRoute, actions: EmptyActions) {
  if (route.query) {
    showStatus(t('Sin resultados para «', 'Cap resultat per a «') + route.query + '»', t('Borrar búsqueda', 'Esborra la cerca'), actions.clearSearch)
  } else if (narrows(route.filter)) {
    showStatus(t('Ningún anime coincide con estos filtros.', 'Cap anime coincideix amb aquests filtres.'), t('Quitar filtros', 'Treu els filtres'), actions.clearFilters)
  } else {
    showStatus(t('No hay animes en esta página.', 'No hi ha animes en aquesta pàgina.'))
  }
}

export function renderResults(result: CatalogPage, route: CatalogRoute, actions: EmptyActions) {
  const pages = Math.ceil(result.total / pageSize)
  const unit = result.total === 1 ? 'anime' : 'animes'
  byID('catalog-count').textContent = result.total >= 0 ? formatNumber(result.total) + ' ' + unit : ''
  byID('current-page').textContent = pages > 1 ? t('Página ', 'Pàgina ') + route.page + ' de ' + formatNumber(pages) : ''
  const cards = result.entries.map((anime, i) => catalogCard(anime, route, i))
  const hasOfficial = renderOfficialResults(result.officialEntries ?? [], route)
  byID('catalog-list-meta').hidden = !cards.length && hasOfficial
  byID('catalog-grid').replaceChildren(...cards.map(card => card.item))
  byID('catalog-status').hidden = true
  if (!cards.length && !hasOfficial) showEmpty(route, actions)
  renderPagination(route, pages, result.hasNext)
  return cards
}

export function renderDetail(anime: Anime | undefined) {
  const frame = byID('detail-cover')
  frame.hidden = !anime
  frame.replaceChildren(...(anime ? [poster(anime.cover, t('Portada de ', 'Portada de ') + anime.title, 'eager')] : []))
  const title = byID('anime-title')
  title.textContent = anime?.title ?? t('Cargando ficha…', 'S’està carregant la fitxa…')
  byID('anime-meta').textContent = anime ? formatAndYear(anime) : ''
  const description = byID('anime-description')
  description.removeAttribute('lang')
  description.textContent = anime
    ? anime.description.trim() || t('Sinopsis no disponible.', 'Sinopsi no disponible.')
    : ''
  document.title = title.textContent + ' · animenow'
}

export function renderSpanishSynopsis(synopsis: Synopsis) {
  const text = synopsis.text.trim()
  if (!text) return
  const description = byID('anime-description')
  description.textContent = text
  description.lang = 'es'
  byID('intro-es').hidden = true
}
