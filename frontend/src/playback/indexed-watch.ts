import { t } from '../shared/i18n'
import type { Anime } from '../catalog/catalog'
import { animePath, episodeNumber } from '../catalog/identity'
import { getJSON } from '../shared/api'
import { button, byID, el } from '../shared/dom'
import { EpisodeGroup, groupFor, groupName, knownPlayer, providerFor, trackFor, trackGroup, type EpisodeOption, type ListedEdition } from './editions'
import type { EpisodeViewing } from './viewing'
import { mountWatch, type PlayerPreference } from './watch'

interface EpisodeSources {
  editions: ListedEdition[]
  partial?: boolean
}

export function mountIndexedWatch(anime: Anime, number: string, signal: AbortSignal, preference: PlayerPreference,
  viewing: EpisodeViewing, requestedGroup?: EpisodeGroup) {
  const versions = byID('watch-versions')
  const status = byID('watch-index-status')
  const message = byID('watch-message')
  const groupLabel = byID('watch-group')
  const options: EpisodeOption[] = []
  let playingGroup: EpisodeGroup | undefined
  let player: AbortController | undefined
  let refreshControls: (() => void) | undefined
  signal.addEventListener('abort', () => player?.abort(), { once: true })
  byID('watch-anime').textContent = anime.title
  groupLabel.textContent = ''
  document.title = anime.title + t(' · Episodio ', ' · Episodi ') + number + ' · animenow'
  message.textContent = t('Consultando las opciones de reproducción…', 'S’estan consultant les opcions de reproducció…')
  if (anime.cover) {
    const cover = el('img')
    cover.alt = ''
    cover.src = anime.cover
    byID('watch-idle').prepend(cover)
  }

  function showGroup(group: EpisodeGroup) {
    if (playingGroup === group) {
      refreshControls?.()
      return
    }
    player?.abort()
    player = new AbortController()
    playingGroup = group
    groupLabel.textContent = groupName(group)
    for (const control of versions.querySelectorAll('button')) {
      control.setAttribute('aria-pressed', String(control.dataset.group === group))
    }
    refreshControls = mountWatch(anime.id, group, options, player.signal, preference, viewing)
  }

  function showRetry() {
    status.hidden = false
    status.replaceChildren(t('La consulta de reproducción está incompleta. ', 'La consulta de reproducció és incompleta. '), button(t('Reintentar', 'Torna-ho a provar'), () => void load(), 'subtle-action'))
  }

  function mergeEditions(data: EpisodeSources) {
    // The index lists chapters. Each episode supplies its own languages and players.
    const received = new Set<EpisodeOption>()
    for (const edition of data.editions) {
      const source = providerFor(edition)
      if (!source || !edition.id || episodeNumber(anime.id, edition.episode) !== number || !trackFor(edition) || !knownPlayer(edition)) continue
      let option = options.find(item => item.source === source && item.edition.id === edition.id)
      if (!option) {
        option = { source, edition }
        options.push(option)
      }
      received.add(option)
    }
    if (!data.partial) {
      for (const old of options.filter(item => !received.has(item))) options.splice(options.indexOf(old), 1)
    }
  }

  function renderGroups(groups: EpisodeGroup[]) {
    versions.replaceChildren()
    versions.hidden = groups.length < 2
    for (const group of groups) {
      const control = button(groupName(group), () => showGroup(group), 'edition-action')
      control.dataset.group = group
      control.setAttribute('aria-pressed', String(group === playingGroup))
      versions.append(control)
    }
  }

  async function load() {
    status.hidden = true
    try {
      const data = await getJSON<EpisodeSources>(animePath(anime.id) + '/playback/list?episode=' + number,
        signal, result => !result.partial)
      if (signal.aborted) return
      mergeEditions(data)
      const groups = Object.values(EpisodeGroup).filter(group => options.some(item => groupFor(item.edition) === group))
      renderGroups(groups)
      if (data.partial) showRetry()
      if (groups.length) {
        const preferred = playingGroup ?? requestedGroup ?? (preference.track ? trackGroup(preference.track) : EpisodeGroup.Subtitled)
        showGroup(groups.includes(preferred) ? preferred : groups[0])
      } else {
        player?.abort()
        playingGroup = undefined
        groupLabel.textContent = ''
        byID('watch-options').replaceChildren()
        message.textContent = data.partial ? ''
          : t('No hay opciones de reproducción en español o catalán para este episodio.', 'Aquest episodi no té opcions de reproducció en castellà o català.')
      }
    } catch {
      if (signal.aborted) return
      showRetry()
      if (!playingGroup) message.textContent = ''
    }
  }
  void load()
}
