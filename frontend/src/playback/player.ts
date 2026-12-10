import { t } from '../shared/i18n'
import { button, el } from '../shared/dom'
import { Host, isOfficialEmbed, playerName, trackFor, trackName, type Edition } from './editions'
import { watchJKAnime } from './jkanime-events'
import { megaStream } from './mega'
import type { PlayerEvents } from './progress'
import { watchYouTube, youtubePlayerURL } from './youtube-events'

export interface PlayerOptions {
  /** The player stays open until this signal aborts. */
  signal: AbortSignal
  events: PlayerEvents
  close(): void
  openOfficial?: () => Promise<void>
  /** A note shown beside the player's name. */
  notice?: HTMLElement
}

export function playEdition(stage: HTMLElement, edition: Edition, options: PlayerOptions) {
  const { signal, events } = options
  const name = playerName(edition)
  const kind = edition.host.kind
  const title = t('Episodio ', 'Episodi ') + edition.episode + ' · ' + trackName(trackFor(edition)!) + ' · ' + name
  const screen = el('div', 'player-screen')
  screen.classList.toggle('player-screen-youtube', kind === Host.YouTubeEmbed)
  stage.replaceChildren(screen, playerHead(name, kind, options))
  stage.hidden = false
  if (window.scrollY === 0 && stage.getBoundingClientRect().bottom > innerHeight &&
      !document.activeElement?.closest('.watch-sources')) {
    stage.scrollIntoView({ block: 'end' })
  }
  if (isOfficialEmbed(kind) || kind === Host.Embed || kind === Host.Desu || kind === Host.Magi) {
    playInFrame(screen, edition, title, signal, events)
  } else {
    playMega(screen, edition.host.url, title, signal, events)
  }
}

function playerHead(name: string, kind: Host, { signal, close, openOfficial, notice }: PlayerOptions) {
  const top = el('div', 'player-head')
  const label = el('span', 'player-name', name)
  if (notice) label.append(notice)
  top.append(label)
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

function playInFrame(screen: HTMLElement, edition: Edition, title: string, signal: AbortSignal, events: PlayerEvents) {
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
  frame.src = youtube ? youtubePlayerURL(edition.host.url, location.origin, events.start) : edition.host.url
  if (youtube) {
    watchYouTube(frame, events, signal, () => {
      // Owners can restrict embedding to their own sites even when YouTube
      // lists the video as embeddable. The header keeps "Abrir en YouTube".
      const notice = el('p', 'player-feedback', t('YouTube no permite ver este vídeo dentro de la app. Puedes abrirlo en YouTube.',
        'YouTube no permet veure aquest vídeo dins de l’app. El pots obrir a YouTube.'))
      notice.setAttribute('role', 'status')
      screen.replaceChildren(notice)
    })
  }
  if (kind === Host.Desu || kind === Host.Magi) watchJKAnime(frame, events, signal)
  screen.append(frame)
}

function followVideo(video: HTMLVideoElement, events: PlayerEvents, signal: AbortSignal) {
  video.addEventListener('loadedmetadata', () => {
    if (events.start > 0) video.currentTime = events.start
    events.seekable(seconds => { video.currentTime = seconds })
  }, { once: true, signal })
  video.addEventListener('timeupdate', () => events.progress(video.currentTime, video.duration), { signal })
  video.addEventListener('pause', () => {
    if (!video.ended) events.paused()
  }, { signal })
  video.addEventListener('ended', () => {
    if (video.ended) events.ended()
  }, { signal })
}

function playMega(screen: HTMLElement, url: string, title: string, signal: AbortSignal, events: PlayerEvents) {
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
    followVideo(video, events, signal)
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
