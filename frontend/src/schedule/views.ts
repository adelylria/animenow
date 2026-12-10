import '../../styles/schedule.css'
import { readFollowed, type FollowedSeries } from '../library/followed'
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

/** The heading and body of a section page such as Inicio or Horario. */
export function createView(root: HTMLElement, title: string, id: string, subtitle = '') {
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

export function timetableShortcut() {
  const link = el('a', 'schedule-shortcut', t('Horario semanal', 'Horari setmanal'))
  link.href = '#/horario'
  link.dataset.nav = ''
  const arrow = el('span', '', '→')
  arrow.setAttribute('aria-hidden', 'true')
  link.append(arrow)
  return link
}

async function load<T>(body: HTMLElement, signal: AbortSignal, read: () => Promise<T>, render: (result: T) => void) {
  const status = el('output', 'view-status schedule-status', t('Cargando programación…', 'S’està carregant la programació…'))
  body.replaceChildren(status)
  try {
    const data = await read()
    if (!signal.aborted) render(data)
  } catch (error) {
    if (signal.aborted) return
    status.textContent = error instanceof Error ? error.message : t('No se pudo cargar la programación.', 'No s’ha pogut carregar la programació.')
    body.append(button(t('Reintentar', 'Torna-ho a provar'), () => void load(body, signal, read, render), 'schedule-option schedule-retry'))
  }
}

/** The episodes JKAnime published last, under their own heading. */
export async function mountLatestEpisodes(section: HTMLElement, followed: Promise<FollowedSeries>, signal: AbortSignal) {
  const heading = el('h2', 'home-section-title', t('Últimos episodios publicados', 'Últims episodis publicats'))
  heading.id = 'latest-title'
  section.setAttribute('aria-labelledby', heading.id)
  const body = el('div')
  section.replaceChildren(heading, body)
  await load(body, signal, () => Promise.all([getJSON<Programming>('/api/programacion', signal), followed]),
    ([result, mine]) => renderProgramming(body, result, mine))
}

export async function mountTimetable(root: HTMLElement, signal: AbortSignal) {
  const { body, caption } = createView(root, t('Horario semanal', 'Horari setmanal'), 'timetable-title')
  const followed = readFollowed(signal)
  await load(body, signal, () => Promise.all([getJSON<Timetable>('/api/horario', signal), followed]), ([result, mine]) => {
    caption.textContent = seasonCaption(result.season)
    caption.hidden = !result.season
    renderTimetable(body, result, mine, signal)
  })
}
