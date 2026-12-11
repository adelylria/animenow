import { button, el } from '../shared/dom'
import { getLocale, t } from '../shared/i18n'
import { formatName } from './catalog'
import {
  demographicChoices, filterFields, filterFormats, genreChoices, recentSort, seasonChoices, sortChoices, sortName,
  statusChoices, yearChoices, type CatalogFilter, type FilterField,
} from './filters'

type Choices = readonly (readonly [string, string])[]

function offer(select: HTMLSelectElement, all: string, choices: Choices) {
  select.replaceChildren(new Option(all, ''), ...choices.map(([value, text]) => new Option(text, value)))
}

function picker(label: string, all: string, choices: Choices) {
  const select = el('select', 'catalog-filter')
  select.setAttribute('aria-label', label)
  offer(select, all, choices)
  return select
}

/** A search lists its best matches first, and can also list the newest first. */
function offerOrders(select: HTMLSelectElement, searching: boolean) {
  offer(select, searching ? t('Más relevantes', 'Més rellevants') : sortName(recentSort), sortChoices(searching))
  select.dataset.searching = String(searching)
}

/**
 * Shows the directory's order and filter pickers. The returned function shows
 * a route's filter; changes are reported through change.
 */
export function catalogFilters(container: HTMLElement, change: (filter?: CatalogFilter) => void) {
  let builtFor: string | undefined
  let selects: Record<FilterField, HTMLSelectElement>
  let clear: HTMLButtonElement

  function read(): CatalogFilter | undefined {
    const filter: CatalogFilter = {}
    for (const field of filterFields) {
      if (selects[field].value) filter[field] = selects[field].value
    }
    return Object.keys(filter).length ? filter : undefined
  }

  function build() {
    builtFor = getLocale()
    // Without a choice, each picker shows what it filters by.
    selects = {
      sort: picker(t('Orden', 'Ordre'), '', []),
      format: picker(t('Formato', 'Format'), t('Formato', 'Format'), filterFormats.map(format => [format, formatName(format)] as const)),
      genre: picker(t('Género', 'Gènere'), t('Género', 'Gènere'), genreChoices()),
      demographic: picker(t('Demografía', 'Demografia'), t('Demografía', 'Demografia'), demographicChoices()),
      status: picker(t('Estado', 'Estat'), t('Estado', 'Estat'), statusChoices()),
      year: picker(t('Año de estreno', 'Any d’estrena'), t('Año', 'Any'), yearChoices().map(year => [year, year] as const)),
      season: picker(t('Temporada', 'Temporada'), t('Temporada', 'Temporada'), seasonChoices()),
    }
    for (const select of Object.values(selects)) select.addEventListener('change', () => change(read()))
    clear = button(t('Quitar filtros', 'Treu els filtres'), () => {
      selects.sort.focus()
      change(undefined)
    }, 'subtle-action catalog-filters-clear')
    container.replaceChildren(...filterFields.map(field => selects[field]), clear)
    container.hidden = false
  }

  return function show(filter: CatalogFilter | undefined, searching: boolean) {
    if (builtFor !== getLocale()) build()
    if (selects.sort.dataset.searching !== String(searching)) offerOrders(selects.sort, searching)
    for (const field of filterFields) selects[field].value = filter?.[field] ?? ''
    clear.hidden = !filter
  }
}
