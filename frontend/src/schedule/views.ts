import '../../styles/schedule.css'
import { readFollowed } from '../library/followed'
import { getJSON } from '../shared/api'
import { el } from '../shared/dom'
import { t } from '../shared/i18n'
import { createView, loadView, shortcutLink } from '../shared/page'
import { popularPlaceholder, renderPopular, type Popular } from './popular'
import { renderProgramming, type Programming } from './programming'
import { renderTimetable, type Timetable } from './timetable'

const catalanSeasons: Record<string, string> = { invierno: 'Hivern', primavera: 'Primavera', verano: 'Estiu', otoño: 'Tardor' }

function seasonCaption(season: string) {
  const match = /^(invierno|primavera|verano|otoño)\s+(\d{4})$/i.exec(season)
  return match ? t(season, `${catalanSeasons[match[1].toLowerCase()]} ${match[2]}`) : season
}

function scheduleMessages() {
  return {
    loading: t('Cargando programación…', 'S’està carregant la programació…'),
    failed: t('No se pudo cargar la programación.', 'No s’ha pogut carregar la programació.'),
  }
}

function popularMessages() {
  return {
    loading: t('Cargando lo más visto…', 'S’està carregant el més vist…'),
    failed: t('No se pudo cargar lo más visto.', 'No s’ha pogut carregar el més vist.'),
  }
}

/** A part of Inicio with its own heading. */
function homeSection(id: string, title: string) {
  const section = el('section', 'schedule-group home-section')
  section.id = id
  const heading = el('h2', 'schedule-group-title', title)
  heading.id = id + '-title'
  section.setAttribute('aria-labelledby', heading.id)
  const body = el('div')
  section.append(heading, body)
  return { section, body }
}

/**
 * Inicio: the series JKAnime's users are watching most, then the episodes it
 * published last, with the followed series marked. Each part loads on its own,
 * so one that fails or takes long leaves the other alone.
 */
export async function mountHome(root: HTMLElement, signal: AbortSignal) {
  const { header, body } = createView(root, t('Inicio', 'Inici'), 'home-title')
  header.append(shortcutLink(t('Horario semanal', 'Horari setmanal'), '#/horario'))
  const popular = homeSection('home-popular', t('Lo más visto', 'El més vist'))
  const latest = homeSection('home-latest', t('Últimos episodios publicados', 'Últims episodis publicats'))
  body.replaceChildren(popular.section, latest.section)
  const followed = readFollowed(signal)
  await Promise.all([
    loadView(popular.body, signal, popularMessages(), () => Promise.all([getJSON<Popular>('/api/populares', signal), followed]),
      ([result, mine]) => renderPopular(popular.body, result, mine, signal), popularPlaceholder),
    loadView(latest.body, signal, scheduleMessages(), () => Promise.all([getJSON<Programming>('/api/programacion', signal), followed]),
      ([result, mine]) => renderProgramming(latest.body, result, mine)),
  ])
}

export async function mountTimetable(root: HTMLElement, signal: AbortSignal) {
  const { body, caption } = createView(root, t('Horario semanal', 'Horari setmanal'), 'timetable-title')
  const followed = readFollowed(signal)
  await loadView(body, signal, scheduleMessages(), () => Promise.all([getJSON<Timetable>('/api/horario', signal), followed]), ([result, mine]) => {
    caption.textContent = seasonCaption(result.season)
    caption.hidden = !result.season
    renderTimetable(body, result, mine, signal)
  })
}
