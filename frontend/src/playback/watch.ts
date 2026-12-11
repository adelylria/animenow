import { t } from '../shared/i18n'
import { animePath, isThreeCatID } from '../catalog/identity'
import { button, byID, el } from '../shared/dom'
import { Audio, groupFor, Host, mayPlayInApp, playerName, Provider, trackFor, trackLanguage, trackName, trackOrder, type EpisodeGroup, type EpisodeOption, type Track } from './editions'
import { playbackSelection } from './selection'
import type { EpisodeViewing } from './viewing'

export interface PlayerPreference {
  track?: Track
  source?: Provider
  kind?: Host
}

// Tengu follows JKAnime's other players: its copy can still be in a preparation queue.
const playerPriority: Host[] = [
  Host.Desu, Host.Magi, Host.Tengu, Host.Mega, Host.Embed, Host.YouTubeEmbed, Host.ThreeCatEmbed, Host.External,
]

function playerOrder(option: EpisodeOption, preference: PlayerPreference) {
  const { edition, source } = option
  if (trackFor(edition) === preference.track && preference.source === source && preference.kind === edition.host.kind) return -1
  return playerPriority.indexOf(edition.host.kind)
}

function inApp(option: EpisodeOption) {
  return option.source !== Provider.ThreeCat && option.edition.host.kind !== Host.External
}

export function mountWatch(animeID: string, group: EpisodeGroup, episodeOptions: EpisodeOption[],
  signal: AbortSignal, preference: PlayerPreference, viewing: EpisodeViewing) {
  const base = animePath(animeID) + '/playback'
  const choices = byID('watch-options')
  const feedback = byID('playback-feedback')
  const message = byID('watch-message')
  const choosePlayer = t('Elige un reproductor.', 'Tria un reproductor.')
  const controls = new Map<string, HTMLButtonElement>()
  const trackOf = new Map<HTMLButtonElement, Track>()
  let options: EpisodeOption[] = []
  let current: Track | undefined
  let started = false

  // Like JKAnime's own page: pick the language, then one of its players.
  const languageField = el('div', 'watch-language')
  const languageLabel = el('label', '', t('Idioma', 'Idioma'))
  const languages = el('select')
  languages.id = 'watch-language'
  languageLabel.htmlFor = languages.id
  languageField.append(languageLabel, languages)
  const players = el('div', 'watch-source-options')
  players.setAttribute('role', 'group')
  choices.replaceChildren(languageField, players)

  const select = playbackSelection(base, signal, byID('playback-player'), feedback, (choice, kind) => {
    for (const control of controls.values()) control.setAttribute('aria-pressed', String(control === choice?.action))
    if (choice) {
      preference.track = trackFor(choice.edition)
      preference.source = choice.source
      preference.kind = choice.edition.host.kind
    }
    message.textContent = kind === Host.External
      ? t('El episodio se ha abierto en el navegador.', 'L’episodi s’ha obert al navegador.')
      : choosePlayer
  }, viewing)

  function trackLabel(track: Track) {
    return isThreeCatID(animeID) && trackLanguage(track) === Audio.Catalan
      ? t('Audio en catalán', 'Àudio en català') : trackName(track)
  }

  async function choose(option: EpisodeOption, action: HTMLButtonElement) {
    started = true
    await select({ ...option, action, remove: () => {
      const pos = episodeOptions.indexOf(option)
      if (pos >= 0) episodeOptions.splice(pos, 1)
      render()
    } })
    if (!signal.aborted && controls.size && byID('playback-player').hidden &&
        !choices.querySelector('button[aria-pressed=true], button[aria-busy=true]')) {
      message.textContent = choosePlayer
    }
  }

  function createControl(option: EpisodeOption, track: Track) {
    const { edition, source } = option
    const external = edition.host.kind === Host.External && !mayPlayInApp(edition)
    const name = playerName(edition)
    const label = external ? t('Ver en ', 'Mira-ho a ') + name + ' ↗' : name
    const action = button(label, () => choose(option, action), 'edition-action')
    if (edition.group && source === Provider.FansubsCat && edition.group !== name) action.append(el('small', '', edition.group))
    Object.assign(action.dataset, { provider: source, kind: edition.host.kind, audio: edition.audio, language: edition.language })
    action.title = [name, edition.group, trackLabel(track)].filter(Boolean).join(' · ')
    action.setAttribute('aria-pressed', 'false')
    trackOf.set(action, track)
    return action
  }

  function updateControls() {
    const present = new Set<string>()
    for (const option of options) {
      const key = option.source + '/' + option.edition.id
      present.add(key)
      let control = controls.get(key)
      if (!control) {
        control = createControl(option, trackFor(option.edition)!)
        controls.set(key, control)
      }
      players.append(control) // Keeps the controls in player order.
    }
    for (const [key, control] of controls) {
      if (!present.has(key)) {
        control.remove()
        controls.delete(key)
        trackOf.delete(control)
      }
    }
  }

  function availableTracks() {
    const tracks = [...new Set(options.map(option => trackFor(option.edition)!))]
    return tracks.sort((a, b) => trackOrder(a) - trackOrder(b))
  }

  function showTrack() {
    for (const [control, track] of trackOf) control.hidden = track !== current
    languages.value = current ?? ''
    players.setAttribute('aria-label', current ? trackLabel(current) : '')
  }

  function updateLanguages(tracks: Track[]) {
    languages.replaceChildren(...tracks.map(track => {
      const option = el('option', '', trackLabel(track))
      option.value = track
      return option
    }))
    languages.disabled = tracks.length < 2
    if (!current || !tracks.includes(current)) {
      current = preference.track && tracks.includes(preference.track) ? preference.track : tracks[0]
    }
    showTrack()
  }

  function startPlayer() {
    const first = options.find(option => trackFor(option.edition) === current && inApp(option))
    if (first) {
      message.textContent = t('Preparando el reproductor…', 'S’està preparant el reproductor…')
      void choose(first, controls.get(first.source + '/' + first.edition.id)!)
    } else {
      message.textContent = t('Elige dónde abrir el episodio.', 'Tria on vols obrir l’episodi.')
    }
  }

  languages.addEventListener('change', () => {
    current = languages.value as Track
    showTrack()
    startPlayer()
  }, { signal })

  function render() {
    options = episodeOptions.filter(option => groupFor(option.edition) === group)
      .sort((a, b) => playerOrder(a, preference) - playerOrder(b, preference))
    byID('watch-episode-title').textContent = options.find(option => option.edition.episodeTitle)?.edition.episodeTitle ?? ''
    updateControls()
    updateLanguages(availableTracks())
    if (!options.length) {
      message.textContent = t('Ya no hay reproductores disponibles para esta versión del episodio.', 'Ja no hi ha reproductors disponibles per a aquesta versió de l’episodi.')
    } else if (!started) {
      started = true
      startPlayer()
    }
  }

  render()
  return render
}
