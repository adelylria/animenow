import { t } from '../shared/i18n'
import { getJSON } from '../shared/api'
import { canOpen, Host, isOfficialEmbed, playerName, Provider, type Edition, type EpisodeOption, type PlaybackResult } from './editions'
import { playEdition } from './player'

interface Choice extends EpisodeOption {
  action: HTMLButtonElement
  remove(): void
}

export function playbackSelection(base: string, signal: AbortSignal, stage: HTMLElement, feedback: HTMLElement,
  selected: (choice?: Choice, kind?: Host) => void, markWatched: () => Promise<void>) {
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

  async function play(verified: Edition, choice: Choice) {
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
    playEdition(stage, verified, verified.episode, active, () => {
      verifying?.abort()
      closePlayer()
      selected()
      choice.action.focus()
    }, () => {
      void markWatched().catch(() => {
        if (!active.aborted) feedback.textContent = t('El episodio terminó, pero no se pudo guardar como visto.',
          'El capítol ha acabat, però no s’ha pogut desar com a vist.')
      })
    }, openOfficial)
  }

  return async (choice: Choice) => {
    const { action, edition, source } = choice
    if (action.getAttribute('aria-busy') === 'true') return
    verifying?.abort()
    verifying = new AbortController()
    const active = verifying.signal
    const query = new URLSearchParams({ episode: edition.episode, provider: source, edition: edition.id })
    const name = playerName(edition)
    action.setAttribute('aria-busy', 'true')
    feedback.textContent = t('Comprobando el episodio ', 'S’està comprovant l’episodi ') + edition.episode + ' · ' + name + '…'
    try {
      const data = await getJSON<PlaybackResult>(base + '?' + query, active, result => !result.unavailable?.length)
      if (active.aborted) return
      const match = data.editions?.find(candidate => candidate.id === edition.id && candidate.episode === edition.episode &&
        candidate.provider === edition.provider && candidate.audio === edition.audio && candidate.language === edition.language &&
        (candidate.host?.kind === edition.host.kind ||
          (isOfficialEmbed(candidate.host?.kind) && source === Provider.ThreeCat && edition.host.kind === Host.External)) &&
        canOpen(candidate))
      if (match) {
        await play(match, choice)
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
