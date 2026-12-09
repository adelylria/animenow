import { button, el } from '../shared/dom'
import { t } from '../shared/i18n'
import { entryList, type ScheduleEntry } from './cards'

const categories = { anime: 'Anime', donghua: 'Donghua', ova: 'OVA' }
type Category = keyof typeof categories

export interface Programming {
  entries: (ScheduleEntry & { category: Category })[]
}

export function renderProgramming(root: HTMLElement, data: Programming) {
  if (!data.entries.length) {
    root.replaceChildren(el('p', 'schedule-empty', t('Todavía no hay episodios en la programación.', 'Encara no hi ha episodis a la programació.')))
    return
  }
  const choices = (Object.keys(categories) as Category[]).filter(key => data.entries.some(entry => entry.category === key))
  const picker = el('fieldset', 'control-group schedule-options')
  picker.setAttribute('aria-label', t('Categoría de la programación', 'Categoria de la programació'))
  const listing = el('div', 'program-list')
  const controls = new Map<Category, HTMLButtonElement>()

  function show(category: Category) {
    for (const [key, control] of controls) control.setAttribute('aria-pressed', String(category === key))
    listing.replaceChildren(entryList(data.entries.filter(entry => entry.category === category)))
  }

  for (const key of choices) {
    const control = button(categories[key], () => {
      history.replaceState({ ...history.state, programmingCategory: key }, '')
      show(key)
    }, 'schedule-option')
    controls.set(key, control)
    picker.append(control)
  }
  picker.hidden = choices.length < 2
  root.replaceChildren(picker, listing)
  const saved = history.state?.programmingCategory
  show(choices.includes(saved) ? saved : choices[0])
}
