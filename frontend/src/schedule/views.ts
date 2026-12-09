import '../../styles/schedule.css'
import { getJSON } from '../shared/api'
import { button, el } from '../shared/dom'
import { t } from '../shared/i18n'
import { renderProgramming, type Programming } from './programming'
import { renderTimetable, type Timetable } from './timetable'

const catalanSeasons: Record<string, string> = { invierno: 'Hivern', primavera: 'Primavera', verano: 'Estiu', otoño: 'Tardor' }

function seasonCaption(season: string) {
  const match = /^(invierno|primavera|verano|otoño)\s+(\d{4})$/i.exec(season)
  return match ? t(season, `${catalanSeasons[match[1].toLowerCase()]} ${match[2]}`) : season
}

function createView(root: HTMLElement, title: string, id: string, subtitle = '') {
  const header = el('header', 'schedule-heading')
  const headings = el('div')
  const heading = el('h1', '', title)
  heading.id = id
  heading.tabIndex = -1
  const caption = el('p', 'schedule-subtitle', subtitle)
  caption.hidden = !subtitle
  headings.append(heading, caption)
  header.append(headings)
  const body = el('div', 'schedule-body')
  root.replaceChildren(header, body)
  return { header, caption, body }
}

async function load<T>(body: HTMLElement, path: string, signal: AbortSignal, render: (result: T) => void) {
  const status = el('output', 'view-status schedule-status', t('Cargando programación…', 'S’està carregant la programació…'))
  body.replaceChildren(status)
  try {
    const data = await getJSON<T>(path, signal)
    if (!signal.aborted) render(data)
  } catch (error) {
    if (signal.aborted) return
    status.textContent = error instanceof Error ? error.message : t('No se pudo cargar la programación.', 'No s’ha pogut carregar la programació.')
    body.append(button(t('Reintentar', 'Torna-ho a provar'), () => void load(body, path, signal, render), 'schedule-option schedule-retry'))
  }
}

export async function mountProgramming(root: HTMLElement, signal: AbortSignal) {
  const { header, body } = createView(root, t('Programación', 'Programació'), 'programming-title', t('Últimos episodios publicados', 'Últims episodis publicats'))
  const timetable = el('a', 'schedule-shortcut', t('Horario semanal', 'Horari setmanal'))
  timetable.href = '#/horario'
  timetable.dataset.nav = ''
  const arrow = el('span', '', '→')
  arrow.setAttribute('aria-hidden', 'true')
  timetable.append(arrow)
  header.append(timetable)
  await load<Programming>(body, '/api/programacion', signal, result => renderProgramming(body, result))
}

export async function mountTimetable(root: HTMLElement, signal: AbortSignal) {
  const { body, caption } = createView(root, t('Horario semanal', 'Horari setmanal'), 'timetable-title')
  await load<Timetable>(body, '/api/horario', signal, result => {
    caption.textContent = seasonCaption(result.season)
    caption.hidden = !result.season
    renderTimetable(body, result, signal)
  })
}
