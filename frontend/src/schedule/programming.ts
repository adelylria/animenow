import { mineToggle, type FollowedSeries } from '../library/followed'
import { button, el } from '../shared/dom'
import { t } from '../shared/i18n'
import { entryList, onlyFollowed, type ScheduleEntry } from './cards'

const categories = { anime: 'Anime', donghua: 'Donghua', ova: 'OVA' }
type Category = keyof typeof categories

export interface Programming {
  entries: (ScheduleEntry & { category: Category })[]
}

export function renderProgramming(root: HTMLElement, data: Programming, followed: FollowedSeries) {
  if (!data.entries.length) {
    root.replaceChildren(el('p', 'schedule-empty', t('Todavía no hay episodios en la programación.', 'Encara no hi ha episodis a la programació.')))
    return
  }
  const choices = (Object.keys(categories) as Category[]).filter(key => data.entries.some(entry => entry.category === key))
  const filters = el('div', 'schedule-filters')
  const picker = el('fieldset', 'control-group schedule-options')
  picker.setAttribute('aria-label', t('Categoría de la programación', 'Categoria de la programació'))
  const listing = el('div', 'program-list')
  const controls = new Map<Category, HTMLButtonElement>()
  const saved = history.state?.programmingCategory
  let category: Category = choices.includes(saved) ? saved : choices[0]
  let mine = followed.size > 0 && history.state?.programmingMine === true

  function show() {
    for (const [key, control] of controls) control.setAttribute('aria-pressed', String(category === key))
    const inCategory = data.entries.filter(entry => entry.category === category)
    const entries = mine ? onlyFollowed(inCategory, followed) : inCategory
    listing.replaceChildren(entries.length ? entryList(entries, followed) : el('p', 'schedule-empty',
      t('Tus series no tienen episodios recientes en esta categoría.', 'Les teves sèries no tenen episodis recents en aquesta categoria.')))
  }

  for (const key of choices) {
    const control = button(categories[key], () => {
      category = key
      history.replaceState({ ...history.state, programmingCategory: key }, '')
      show()
    }, 'schedule-option')
    controls.set(key, control)
    picker.append(control)
  }
  picker.hidden = choices.length < 2
  filters.append(picker)
  if (followed.size) {
    filters.append(mineToggle(mine, pressed => {
      mine = pressed
      history.replaceState({ ...history.state, programmingMine: pressed }, '')
      show()
    }))
  }
  root.replaceChildren(filters, listing)
  show()
}
