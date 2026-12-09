import { button, el } from '../shared/dom'
import { getLocale, t } from '../shared/i18n'
import { entryList, type ScheduleEntry } from './cards'

const weekdaysByLocale = {
  es: ['Toda la semana', 'Lunes', 'Martes', 'Miércoles', 'Jueves', 'Viernes', 'Sábado', 'Domingo'],
  ca: ['Tota la setmana', 'Dilluns', 'Dimarts', 'Dimecres', 'Dijous', 'Divendres', 'Dissabte', 'Diumenge'],
}

export interface Timetable {
  season: string
  days: { day: number; entries: ScheduleEntry[] }[]
}

function searchable(text: string) {
  return text.toLocaleLowerCase(getLocale()).normalize('NFD').replaceAll(/\p{M}/gu, '').trim()
}

export function renderTimetable(root: HTMLElement, data: Timetable, signal: AbortSignal) {
  const weekdays = weekdaysByLocale[getLocale()]
  const toolbar = el('div', 'schedule-toolbar')
  const fieldset = el('fieldset', 'control-group schedule-options')
  fieldset.setAttribute('aria-label', t('Día de emisión', 'Dia d’emissió'))
  const controls = new Map<number, HTMLButtonElement>()
  const label = el('label', 'search-box schedule-filter')
  const glass = el('span', 'magnifier')
  glass.setAttribute('aria-hidden', 'true')
  const input = el('input')
  input.type = 'search'
  input.placeholder = t('Filtrar por título', 'Filtra per títol')
  input.setAttribute('aria-label', t('Filtrar el horario por título', 'Filtra l’horari per títol'))
  input.value = history.state?.timetableQuery ?? ''
  label.append(glass, input)
  const count = el('output', 'schedule-count')
  const listing = el('div', 'schedule-groups')
  let day = Number(history.state?.timetableDay ?? (new Date().getDay() || 7))

  function render() {
    const query = searchable(input.value)
    const groups: HTMLElement[] = []
    let total = 0
    for (const group of data.days) {
      if (day && group.day !== day) continue
      const entries = group.entries.filter(entry => searchable(entry.title).includes(query))
      if (!entries.length) continue
      const section = el('section', 'schedule-group')
      section.append(el('h2', 'schedule-group-title', weekdays[group.day]), entryList(entries, true))
      groups.push(section)
      total += entries.length
    }
    for (const [value, control] of controls) control.setAttribute('aria-pressed', String(value === day))
    count.textContent = total === 1 ? t('1 serie', '1 sèrie') : total + t(' series', ' sèries')
    listing.replaceChildren(...groups)
    if (!total) listing.append(el('p', 'schedule-empty', query
      ? t('Ningún título coincide con tu búsqueda.', 'Cap títol coincideix amb la cerca.')
      : t('Sin series programadas para esta selección.', 'Sense sèries programades per a aquesta selecció.')))
  }

  function update() {
    history.replaceState({ ...history.state, timetableDay: day, timetableQuery: input.value }, '')
    render()
  }

  for (const [index, name] of weekdays.entries()) {
    const control = button(name, () => { day = index; update() }, 'schedule-option')
    controls.set(index, control)
    fieldset.append(control)
  }
  const todayBadge = el('span', 'schedule-today', t('Hoy', 'Avui'))
  todayBadge.setAttribute('aria-hidden', 'true')
  let todayControl: HTMLButtonElement | undefined
  let midnightTimer: number
  function markToday() {
    const now = new Date()
    todayControl?.removeAttribute('aria-current')
    todayControl = controls.get(now.getDay() || 7)
    todayControl?.setAttribute('aria-current', 'date')
    todayControl?.append(todayBadge)
    now.setHours(24, 0, 0, 0)
    midnightTimer = globalThis.setTimeout(markToday, now.getTime() - Date.now())
  }
  markToday()
  signal.addEventListener('abort', () => clearTimeout(midnightTimer), { once: true })
  input.addEventListener('input', update)
  toolbar.append(fieldset, label)
  root.replaceChildren(toolbar, count, listing)
  render()
}
