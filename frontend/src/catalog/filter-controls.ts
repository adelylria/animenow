import { button, el } from '../shared/dom'
import { getLocale, t } from '../shared/i18n'
import { formatName } from './catalog'
import { filterFormats, genreChoices, yearChoices, type CatalogFilter } from './filters'

type Field = keyof CatalogFilter

function picker(label: string, all: string, choices: readonly (readonly [string, string])[]) {
  const select = el('select', 'catalog-filter')
  select.setAttribute('aria-label', label)
  select.add(new Option(all, ''))
  for (const [value, text] of choices) select.add(new Option(text, value))
  return select
}

/**
 * Shows the directory's format, genre and year pickers. The returned function
 * shows a route's filter; changes are reported through change.
 */
export function catalogFilters(container: HTMLElement, change: (filter?: CatalogFilter) => void) {
  let builtFor: string | undefined
  let selects: Record<Field, HTMLSelectElement>
  let clear: HTMLButtonElement

  function read(): CatalogFilter | undefined {
    const filter: CatalogFilter = {}
    for (const [key, select] of Object.entries(selects) as [Field, HTMLSelectElement][]) {
      if (select.value) filter[key] = select.value
    }
    return Object.keys(filter).length ? filter : undefined
  }

  function build() {
    builtFor = getLocale()
    selects = {
      format: picker(t('Formato', 'Format'), t('Todos los formatos', 'Tots els formats'),
        filterFormats.map(format => [format, formatName(format)] as const)),
      genre: picker(t('Género', 'Gènere'), t('Todos los géneros', 'Tots els gèneres'), genreChoices()),
      year: picker(t('Año de estreno', 'Any d’estrena'), t('Todos los años', 'Tots els anys'),
        yearChoices().map(year => [year, year] as const)),
    }
    for (const select of Object.values(selects)) select.addEventListener('change', () => change(read()))
    clear = button(t('Quitar filtros', 'Treu els filtres'), () => {
      selects.format.focus()
      change(undefined)
    }, 'subtle-action catalog-filters-clear')
    container.replaceChildren(...Object.values(selects), clear)
    container.hidden = false
  }

  return function show(filter?: CatalogFilter) {
    if (builtFor !== getLocale()) build()
    for (const [key, select] of Object.entries(selects) as [Field, HTMLSelectElement][]) select.value = filter?.[key] ?? ''
    clear.hidden = !filter
  }
}
