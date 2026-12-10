import { t } from '../shared/i18n'
import { button, el } from '../shared/dom'
import { Host, isOfficialEmbed, playerName, trackFor, trackName, type Edition } from './editions'
import { megaStream } from './mega'
import { watchYouTubeEnd, youtubePlayerURL } from './youtube-events'

export function playEdition(stage: HTMLElement, edition: Edition, episode: string, signal: AbortSignal,
  close: () => void, ended: () => void, openOfficial?: () => Promise<void>) {
  const name = playerName(edition)
  const kind = edition.host.kind
  const title = t('Episodio ', 'Episodi ') + episode + ' · ' + trackName(trackFor(edition)!) + ' · ' + name
  const screen = el('div', 'player-screen')
  screen.classList.toggle('player-screen-youtube', kind === Host.YouTubeEmbed)
  stage.replaceChildren(screen, playerHead(name, kind, signal, close, openOfficial))
  stage.hidden = false
  if (window.scrollY === 0 && stage.getBoundingClientRect().bottom > innerHeight &&
      !document.activeElement?.closest('.watch-sources')) {
    stage.scrollIntoView({ block: 'end' })
  }
  if (isOfficialEmbed(kind) || kind === Host.Embed || kind === Host.Desu || kind === Host.Magi) {
    playInFrame(screen, edition, title, signal, ended)
  } else {
    playMega(screen, edition.host.url, title, signal, ended)
  }
}

function playerHead(name: string, kind: Host, signal: AbortSignal, close: () => void, openOfficial?: () => Promise<void>) {
  const top = el('div', 'player-head')
  top.append(el('span', '', name))
  if (openOfficial) {
    const label = kind === Host.YouTubeEmbed ? t('Abrir en YouTube', 'Obre a YouTube') : t('Abrir en 3Cat', 'Obre a 3Cat')
    const link = button(label, async () => {
      link.disabled = true
      try {
        await openOfficial()
      } finally {
        if (!signal.aborted) link.disabled = false
      }
    }, 'subtle-action')
    top.append(link)
  }
  top.append(button(t('Cerrar reproductor', 'Tanca el reproductor'), close, 'subtle-action'))
  return top
}

function playInFrame(screen: HTMLElement, edition: Edition, title: string, signal: AbortSignal, ended: () => void) {
  const kind = edition.host.kind
  const youtube = kind === Host.YouTubeEmbed
  const frame = el('iframe')
  frame.title = title
  frame.allow = (youtube ? "autoplay 'none'; " : 'autoplay; ') + 'fullscreen; encrypted-media; picture-in-picture'
  frame.allowFullscreen = true
  frame.sandbox.add('allow-scripts', 'allow-same-origin')
  if (kind === Host.Embed) frame.sandbox.add('allow-presentation')
  // The official players need the embedding origin to load the video.
  frame.referrerPolicy = isOfficialEmbed(kind) ? 'strict-origin' : 'no-referrer'
  frame.src = youtube ? youtubePlayerURL(edition.host.url, location.origin) : edition.host.url
  if (youtube) {
    watchYouTubeEnd(frame, ended, signal, () => {
      // Owners can restrict embedding to their own sites even when YouTube
      // lists the video as embeddable. The header keeps "Abrir en YouTube".
      const notice = el('p', 'player-feedback', t('YouTube no permite ver este vídeo dentro de la app. Puedes abrirlo en YouTube.',
        'YouTube no permet veure aquest vídeo dins de l’app. El pots obrir a YouTube.'))
      notice.setAttribute('role', 'status')
      screen.replaceChildren(notice)
    })
  }
  if (kind === Host.Desu || kind === Host.Magi) {
    window.addEventListener('message', event => {
      if (event.isTrusted && event.origin === 'https://jkanime.net' && event.source === frame.contentWindow &&
        event.data === 'animenow:jk-video-ended') ended()
    }, { signal })
  }
  screen.append(frame)
}

function playMega(screen: HTMLElement, url: string, title: string, signal: AbortSignal, ended: () => void) {
  const status = el('p', 'player-feedback', t('Abriendo el vídeo de MEGA…', 'S’està obrint el vídeo de MEGA…'))
  status.setAttribute('role', 'status')
  screen.append(status)
  void megaStream(url, signal).then(stream => {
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
    video.src = stream
    screen.replaceChildren(video)
    // Some webviews require the user to press the native Play button after the async open.
    void video.play().catch(() => {})
  }).catch(error => {
    if (!signal.aborted) status.textContent = error instanceof Error ? error.message : t('No se pudo abrir el vídeo.', 'No s’ha pogut abrir el vídeo.')
  })
}
