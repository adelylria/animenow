import '../../styles/schedule.css'
import { readFollowed } from '../library/followed'
import { getJSON } from '../shared/api'
import { t } from '../shared/i18n'
import { createView, loadView, shortcutLink } from '../shared/page'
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

/** Inicio: the episodes JKAnime published last, with the followed series marked. */
export async function mountHome(root: HTMLElement, signal: AbortSignal) {
  const { header, body } = createView(root, t('Inicio', 'Inici'), 'home-title', t('Últimos episodios publicados', 'Últims episodis publicats'))
  header.append(shortcutLink(t('Horario semanal', 'Horari setmanal'), '#/horario'))
  const followed = readFollowed(signal)
  await loadView(body, signal, scheduleMessages(), () => Promise.all([getJSON<Programming>('/api/programacion', signal), followed]),
    ([result, mine]) => renderProgramming(body, result, mine))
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
