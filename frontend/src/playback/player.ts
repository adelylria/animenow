import { t } from '../shared/i18n'
import { button, el } from '../shared/dom'
import { Host, playerName, trackFor, trackName, type Edition } from './editions'
import { megaStream } from './mega'

export function playEdition(stage: HTMLElement, edition: Edition, episode: string, signal: AbortSignal,
  close: () => void, ended: () => void) {
  const name = playerName(edition)
  const title = t('Episodio ', 'Episodi ') + episode + ' · ' + trackName(trackFor(edition)!) + ' · ' + name
  const top = el('div', 'player-head')
  top.append(el('span', '', name), button(t('Cerrar reproductor', 'Tanca el reproductor'), close, 'subtle-action'))
  const screen = el('div', 'player-screen')
  stage.replaceChildren(screen, top)
  stage.hidden = false
  if (window.scrollY === 0 && stage.getBoundingClientRect().bottom > innerHeight &&
      !document.activeElement?.closest('.watch-sources')) {
    stage.scrollIntoView({ block: 'end' })
  }
  if (edition.host.kind === Host.Embed || edition.host.kind === Host.Desu || edition.host.kind === Host.Magi) {
    const frame = el('iframe')
    frame.title = title
    frame.allow = 'autoplay; fullscreen; encrypted-media; picture-in-picture'
    frame.allowFullscreen = true
    frame.sandbox.add('allow-scripts', 'allow-same-origin')
    if (edition.host.kind === Host.Embed) frame.sandbox.add('allow-presentation')
    frame.referrerPolicy = 'no-referrer'
    frame.src = edition.host.url
    if (edition.host.kind === Host.Desu || edition.host.kind === Host.Magi) {
      window.addEventListener('message', event => {
        if (event.isTrusted && event.origin === 'https://jkanime.net' && event.source === frame.contentWindow &&
          event.data === 'animenow:jk-video-ended') ended()
      }, { signal })
    }
    screen.append(frame)
    return
  }

  const status = el('p', 'player-feedback', t('Abriendo el vídeo de MEGA…', 'S’està obrint el vídeo de MEGA…'))
  status.setAttribute('role', 'status')
  screen.append(status)
  void megaStream(edition.host.url, signal).then(url => {
    if (signal.aborted) return
    const video = el('video')
    video.controls = true
    video.playsInline = true
    video.preload = 'metadata'
    video.setAttribute('aria-label', title)
    video.addEventListener('ended', () => {
      if (video.ended) ended()
    }, { signal })
    video.addEventListener('error', () => {
      status.textContent = t('No se pudo reproducir el vídeo. Puedes volver a seleccionar el reproductor.', 'No s’ha pogut reproduir el vídeo. Pots tornar a seleccionar el reproductor.')
      screen.replaceChildren(status)
    }, { once: true, signal })
    signal.addEventListener('abort', () => {
      video.pause()
      video.removeAttribute('src')
      video.load()
    }, { once: true })
    video.src = url
    screen.replaceChildren(video)
    // Some webviews require the user to press the native Play button after the async open.
    void video.play().catch(() => {})
  }).catch(error => {
    if (!signal.aborted) status.textContent = error instanceof Error ? error.message : t('No se pudo abrir el vídeo.', 'No s’ha pogut obrir el vídeo.')
  })
}
