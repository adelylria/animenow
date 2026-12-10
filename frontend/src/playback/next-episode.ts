import { upcomingEpisodes } from '../library/api'
import { byID, el } from '../shared/dom'
import { t } from '../shared/i18n'

const countdownSeconds = 10

function action(text: string, className: string) {
  const control = el('button', className, text)
  control.type = 'button'
  return control
}

function countdownPanel(episode: string) {
  const panel = el('div', 'next-countdown')
  panel.setAttribute('role', 'group')
  panel.setAttribute('aria-label', t('Siguiente episodio', 'Episodi següent'))
  const seconds = el('span', 'next-countdown-time')
  // The group is announced once; the seconds would repeat it every second.
  seconds.setAttribute('aria-hidden', 'true')
  const message = el('p', '', t('Episodio ', 'Episodi ') + episode)
  message.append(seconds)
  const watchNow = action(t('Ver ahora', 'Mira’l ara'), 'next-countdown-now')
  const cancel = action(t('Cancelar', 'Cancel·la'), 'subtle-action')
  panel.append(message, watchNow, cancel)
  return { panel, watchNow, cancel, show: (left: number) => { seconds.textContent = ' en ' + left + ' s' } }
}

// A countdown over a player in full screen would stay out of sight.
function leaveFullscreen(stage: HTMLElement) {
  if (document.fullscreenElement && stage.contains(document.fullscreenElement)) void document.exitFullscreen().catch(() => {})
}

function focusIsFree(stage: HTMLElement) {
  const active = document.activeElement
  return !active || active === document.body || stage.contains(active)
}

/**
 * Looks up the episode after the current one. When there is one, its link
 * joins the episode navigation, and the returned function counts down to it
 * over the player once a video ends.
 */
export function mountNextEpisode(animeID: string, number: string, href: (number: string) => string, signal: AbortSignal) {
  const link = byID<HTMLAnchorElement>('watch-next')
  link.hidden = true
  let next: string | undefined

  upcomingEpisodes([{ anime: animeID, after: number }], signal).then(found => {
    const episode = [...found.values()][0]?.episode
    if (!episode || signal.aborted) return
    next = episode.number
    const arrow = el('span', '', '→')
    arrow.setAttribute('aria-hidden', 'true')
    link.replaceChildren(el('span', '', t('Siguiente: episodio ', 'Següent: episodi ') + next), arrow)
    link.href = href(next)
    link.hidden = false
  }).catch(() => {})

  return function countDown(stage: HTMLElement, session: AbortSignal) {
    const screen = stage.querySelector('.player-screen')
    if (!next || !screen || session.aborted || signal.aborted || screen.querySelector('.next-countdown')) return
    const { panel, watchNow, cancel, show } = countdownPanel(next)
    let left = countdownSeconds
    const timer = setInterval(tick, 1000)

    function tick() {
      left--
      if (!panel.isConnected) stop()
      else if (left > 0) show(left)
      else go()
    }
    function stop() {
      clearInterval(timer)
      const focused = panel.contains(document.activeElement)
      panel.remove()
      if (focused) stage.querySelector<HTMLElement>('video, iframe')?.focus({ preventScroll: true })
    }
    function go() {
      stop()
      link.click()
    }

    watchNow.addEventListener('click', go)
    cancel.addEventListener('click', stop)
    session.addEventListener('abort', stop, { once: true })
    show(left)
    screen.append(panel)
    leaveFullscreen(stage)
    if (focusIsFree(stage)) watchNow.focus({ preventScroll: true })
  }
}
