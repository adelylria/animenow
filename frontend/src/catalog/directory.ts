import { byID } from '../shared/dom'
import { t } from '../shared/i18n'
import { loadPublishedCounts } from './published-counts'
import { getCatalog, pageSize, type CatalogPage } from './catalog'
import { catalogFilters } from './filter-controls'
import { narrows, sortName, type CatalogFilter } from './filters'
import { readRoute, routeHash, type CatalogRoute } from './routes'
import { renderResults, showStatus } from './views'

function listHeading(route: CatalogRoute) {
  if (route.query) return t('Resultados de búsqueda', 'Resultats de la cerca')
  if (narrows(route.filter)) return t('Resultados filtrados', 'Resultats filtrats')
  return sortName(route.filter?.sort ?? '') || t('Estrenos recientes', 'Estrenes recents')
}

export function catalogDirectory(navigate: (restore?: boolean) => void, cancelRequest: () => void) {
  const search = byID<HTMLInputElement>('search')
  const directory = byID('directory')
  let typing: ReturnType<typeof setTimeout> | undefined
  let previousPage: { data: CatalogPage; expires: number } | undefined

  function clearResults() {
    byID('catalog-grid').replaceChildren()
    byID('official-catalog-grid').replaceChildren()
    byID('official-catalog').hidden = true
    byID('catalog-list-meta').hidden = false
    byID('pagination').hidden = true
    byID('catalog-status').hidden = true
    byID('current-page').textContent = ''
  }

  // Changes from the search box and the filters replace the listing in place.
  function replaceListing(route: CatalogRoute, delay: number) {
    clearTimeout(typing)
    cancelRequest()
    history.replaceState(null, '', routeHash(route))
    byID('catalog-count').textContent = t('Buscando…', 'S’està cercant…')
    byID('catalog-order').textContent = listHeading(route)
    clearResults()
    typing = setTimeout(() => navigate(false), delay)
  }

  const showFilters = catalogFilters(byID('catalog-filters'), (filter?: CatalogFilter) => {
    replaceListing({ query: search.value, page: 1, filter }, 0)
  })

  function focusView() {
    const state = history.state
    const cards = directory.querySelectorAll<HTMLAnchorElement>('.anime-card')
    const card = [...cards].find(link => link.dataset.id === state?.focusID)
    const target = card ?? byID('catalog-title')
    target.focus({ preventScroll: true })
    window.scrollTo(0, state?.scroll ?? 0)
    // A resize or zoom can move the selected card to a different grid row.
    if (card && (state.viewWidth !== innerWidth || state.viewHeight !== innerHeight)) {
      card.scrollIntoView({ block: 'nearest' })
    }
  }

  async function openList(route: CatalogRoute, signal: AbortSignal, restore: boolean) {
    document.title = t('Directorio de anime', 'Directori d’anime') + ' · animenow'
    search.value = route.query
    showFilters(route.filter, route.query.trim() !== '')
    byID('catalog-order').textContent = listHeading(route)
    clearResults()
    byID('catalog-count').textContent = route.query ? t('Buscando…', 'S’està cercant…') : t('Cargando catálogo…', 'S’està carregant el catàleg…')
    try {
      const result = await getCatalog(route.query, route.page, route.filter, signal)
      if (signal.aborted) return
      const last = Math.max(1, Math.ceil(result.total / pageSize))
      if (result.total >= 0 && route.page > last) {
        history.replaceState(null, '', routeHash({ ...route, page: last }))
        navigate(restore)
        return
      }
      previousPage = { data: result, expires: Date.now() + 60_000 }
      const cards = renderResults(result, route, {
        clearSearch() {
          history.replaceState(null, '', routeHash({ query: '', page: 1, filter: route.filter }))
          navigate(false)
          search.focus()
        },
        clearFilters() {
          history.replaceState(null, '', routeHash({ query: route.query, page: 1 }))
          navigate(false)
          search.focus()
        },
      })
      loadPublishedCounts(cards, signal, result.published)
      if (restore) focusView()
    } catch {
      if (signal.aborted) return
      byID('catalog-count').textContent = ''
      showStatus(t('No se pudo cargar el catálogo.', 'No s’ha pogut carregar el catàleg.'), t('Reintentar', 'Torna-ho a provar'), () => navigate(false))
    }
  }

  search.addEventListener('input', () => {
    replaceListing({ query: search.value, page: 1, filter: readRoute(location.hash).filter }, 350)
  })

  return {
    show: openList,
    cancelTyping: () => clearTimeout(typing),
    find(id: string) {
      if (!previousPage || previousPage.expires <= Date.now()) return
      return previousPage.data.entries.find(entry => entry.id === id) ??
        previousPage.data.officialEntries?.find(entry => entry.id === id)
    },
  }
}
