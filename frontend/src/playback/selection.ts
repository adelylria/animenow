import { t } from '../shared/i18n'
import { getJSON } from '../shared/api'
import { within } from '../shared/async'
import { button, el } from '../shared/dom'
import type { Position } from '../library/api'
import {
  canOpen, Host, isOfficialEmbed, playerName, Provider, reportsProgress,
  type Edition, type EpisodeOption, type ListedEdition, type PlaybackResult,
} from './editions'
import { playEdition } from './player'
import { formatPosition, resumeFrom, trackProgress } from './progress'
import type { EpisodeViewing } from './viewing'

interface Choice extends EpisodeOption {
  action: HTMLButtonElement
  remove(): void
}

// Playback never waits longer than this for the saved position.
const positionWait = 4000

async function startFor(edition: Edition, saved: Promise<Position | undefined>) {
  return reportsProgress(edition.host.kind) ? resumeFrom(await within(saved, positionWait)) : 0
}

function matchesChoice(candidate: Edition, edition: ListedEdition, source: Provider) {
  return candidate.id === edition.id && candidate.episode === edition.episode &&
    candidate.provider === edition.provider && candidate.audio === edition.audio && candidate.language === edition.language &&
    (candidate.host?.kind === edition.host.kind ||
      (isOfficialEmbed(candidate.host?.kind) && source === Provider.ThreeCat && edition.host.kind === Host.External)) &&
    canOpen(candidate)
}

export function playbackSelection(base: string, signal: AbortSignal, stage: HTMLElement, feedback: HTMLElement,
  selected: (choice?: Choice, kind?: Host) => void, viewing: EpisodeViewing) {
  let verifying: AbortController | undefined
  let session: AbortController | undefined
  function closePlayer() {
    session?.abort()
    stage.replaceChildren()
    stage.hidden = true
  }
  function stop() {
    verifying?.abort()
    closePlayer()
    feedback.textContent = ''
  }
  stop()
  signal.addEventListener('abort', stop, { once: true })
  window.addEventListener('pagehide', stop, { signal })

  const openError = () => t('No se pudo abrir el reproductor oficial.', 'No s’ha pogut obrir el reproductor oficial.')
  async function openInBrowser(url: string, active: AbortSignal) {
    const response = await fetch('/api/playback/open', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url }), signal: active,
    })
    if (!response.ok) throw new Error(openError())
    if (!active.aborted) {
      feedback.textContent = t('Se ha abierto el episodio en el navegador.', 'L’episodi s’ha obert al navegador.')
    }
  }

  function offerRestart(notice: HTMLElement, seek: (seconds: number) => void) {
    notice.append(' ', button(t('Empezar desde el principio', 'Comença des del principi'), () => {
      seek(0)
      notice.remove()
      stage.querySelector<HTMLElement>('video, iframe')?.focus({ preventScroll: true })
    }, 'subtle-action'))
  }

  async function play(verified: Edition, choice: Choice, start: number) {
    closePlayer()
    session = new AbortController()
    const active = session.signal
    if (verified.host.kind === Host.External) {
      await openInBrowser(verified.host.url, active)
      if (!active.aborted) selected(choice, verified.host.kind)
      return
    }
    feedback.textContent = ''
    selected(choice, verified.host.kind)
    const officialPage = isOfficialEmbed(verified.host.kind) ? verified.pageUrl : undefined
    const openOfficial = officialPage ? async () => {
      try {
        await openInBrowser(officialPage, active)
      } catch {
        if (!active.aborted) feedback.textContent = openError()
      }
    } : undefined
    const notice = start > 0 ? el('span', 'player-resume',
      t(' · Continúas donde lo dejaste (', ' · Continues on ho vas deixar (') + formatPosition(start) + ')') : undefined
    const events = trackProgress({
      save: position => viewing.savePosition(position),
      completed: () => {
        viewing.markWatched().catch(() => {
          if (!active.aborted) feedback.textContent = t('No se pudo guardar el episodio como visto.', 'No s’ha pogut desar l’episodi com a vist.')
        })
      },
      ended: () => viewing.ended(stage, active),
      seekable: notice ? seek => offerRestart(notice, seek) : undefined,
    }, start, active)
    playEdition(stage, verified, { signal: active, events, notice, openOfficial, close: () => {
      verifying?.abort()
      closePlayer()
      selected()
      choice.action.focus()
    } })
  }

  return async (choice: Choice) => {
    const { action, edition, source } = choice
    if (action.getAttribute('aria-busy') === 'true') return
    verifying?.abort()
    verifying = new AbortController()
    const active = verifying.signal
    // The saved position loads while the episode is checked.
    const saved = viewing.position(active).catch(() => undefined)
    const query = new URLSearchParams({ episode: edition.episode, provider: source, edition: edition.id })
    const name = playerName(edition)
    action.setAttribute('aria-busy', 'true')
    feedback.textContent = t('Comprobando el episodio ', 'S’està comprovant l’episodi ') + edition.episode + ' · ' + name + '…'
    try {
      const data = await getJSON<PlaybackResult>(base + '?' + query, active, result => !result.unavailable?.length)
      if (active.aborted) return
      const match = data.editions?.find(candidate => matchesChoice(candidate, edition, source))
      if (match) {
        const start = await startFor(match, saved)
        if (!active.aborted) await play(match, choice, start)
      } else if (data.unavailable?.length) {
        throw new Error(t('No se pudo comprobar la reproducción.', 'No s’ha pogut comprovar la reproducció.'))
      } else {
        const hadFocus = document.activeElement === action
        choice.remove()
        feedback.textContent = t('Esta opción de reproducción ya no está disponible.', 'Aquesta opció de reproducció ja no està disponible.')
        if (hadFocus) feedback.focus({ preventScroll: true })
      }
    } catch (error) {
      if (active.aborted) return
      feedback.textContent = (error instanceof Error ? error.message : t('No se pudo comprobar la edición.', 'No s’ha pogut comprovar l’edició.')) + t(' Puedes volver a seleccionar el reproductor.', ' Pots tornar a seleccionar el reproductor.')
    } finally {
      action.removeAttribute('aria-busy')
    }
  }
}
