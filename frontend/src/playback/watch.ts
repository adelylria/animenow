import { t } from '../shared/i18n'
import { animePath } from '../catalog/identity'
import { button, byID, el } from '../shared/dom'
import { Audio, groupFor, Host, playerName, Provider, trackFor, trackLanguage, trackName, type EpisodeGroup, type EpisodeOption, type Track } from './editions'
import { playbackSelection } from './selection'

export interface PlayerPreference {
  track?: Track
  source?: Provider
  kind?: Host
}

const playerPriority = [Host.Desu, Host.Magi, Host.Mega, Host.Embed, Host.External]

function playerOrder(option: EpisodeOption, preference: PlayerPreference) {
  const { edition, source } = option
  const track = trackFor(edition)!
  if (preference.track === track && preference.source === source && preference.kind === edition.host.kind) return -1
  const rank = playerPriority.indexOf(edition.host.kind)
  return (trackLanguage(track) === Audio.Catalan ? 10 : 0) + rank
}

export function mountWatch(animeID: string, group: EpisodeGroup, episodeOptions: EpisodeOption[],
  signal: AbortSignal, preference: PlayerPreference, markWatched: () => Promise<void>) {
  const base = animePath(animeID) + '/playback'
  const choices = byID('watch-options')
  const feedback = byID('playback-feedback')
  const message = byID('watch-message')
  const choosePlayer = t('Elige un reproductor.', 'Tria un reproductor.')
  const controls = new Map<string, HTMLButtonElement>()
  const tracks = new Map<Track, HTMLElement>()
  let started = false

  choices.replaceChildren()
  const select = playbackSelection(base, signal, byID('playback-player'), feedback, choice => {
    for (const control of controls.values()) control.setAttribute('aria-pressed', String(control === choice?.action))
    if (choice) {
      preference.track = trackFor(choice.edition)
      preference.source = choice.source
      preference.kind = choice.edition.host.kind
    }
    message.textContent = choice?.edition.host.kind === Host.External ? t('El episodio se ha abierto en el navegador.', 'L’episodi s’ha obert al navegador.') : choosePlayer
  }, markWatched)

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
    let panel = tracks.get(track)
    if (!panel) {
      panel = el('div', 'watch-track')
      panel.dataset.track = track
      panel.append(el('h3', '', trackName(track)), el('div', 'watch-source-options'))
      if (trackLanguage(track) === Audio.Spanish) choices.prepend(panel)
      else choices.append(panel)
      tracks.set(track, panel)
    }
    const external = edition.host.kind === Host.External
    const name = playerName(edition)
    const label = external ? t('Ver en ', 'Mira-ho a ') + name + ' ↗' : name
    const action = button(label, () => choose(option, action), 'edition-action')
    if (edition.group && source === Provider.FansubsCat && edition.group !== name) action.append(el('small', '', edition.group))
    Object.assign(action.dataset, { provider: source, kind: edition.host.kind, audio: edition.audio, language: edition.language })
    action.title = [name, edition.group, trackName(track)].filter(Boolean).join(' · ')
    action.setAttribute('aria-pressed', 'false')
    panel.lastElementChild!.append(action)
    return action
  }

  function updateControls(options: EpisodeOption[]) {
    const present = new Set<string>()
    for (const option of options) {
      const key = option.source + '/' + option.edition.id
      present.add(key)
      if (!controls.has(key)) controls.set(key, createControl(option, trackFor(option.edition)!))
    }
    for (const [key, control] of controls) {
      if (!present.has(key)) {
        control.remove()
        controls.delete(key)
      }
    }
    for (const [track, panel] of tracks) {
      if (!panel.querySelector('button')) {
        panel.remove()
        tracks.delete(track)
      }
    }
  }

  function startPlayer(options: EpisodeOption[]) {
    if (started) return
    const first = options.find(option => option.edition.host.kind !== Host.External)
    if (first) {
      message.textContent = t('Preparando el reproductor…', 'S’està preparant el reproductor…')
      void choose(first, controls.get(first.source + '/' + first.edition.id)!)
    } else {
      message.textContent = t('Elige dónde abrir el episodio.', 'Tria on vols obrir l’episodi.')
    }
  }

  function render() {
    const options = episodeOptions.filter(option => groupFor(option.edition) === group)
      .sort((a, b) => playerOrder(a, preference) - playerOrder(b, preference))
    byID('watch-episode-title').textContent = options.find(option => option.edition.episodeTitle)?.edition.episodeTitle ?? ''
    updateControls(options)
    if (options.length) {
      startPlayer(options)
    } else {
      message.textContent = t('Ya no hay reproductores disponibles para esta versión del episodio.', 'Ja no hi ha reproductors disponibles per a aquesta versió de l’episodi.')
    }
  }

  render()
  return render
}
