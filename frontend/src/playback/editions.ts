import { t } from '../shared/i18n'

export interface ListedEdition {
  id: string
  episode: string
  episodeTitle?: string
  provider: string
  group: string
  audio: string
  language: string
  host: { kind: Host }
}

export interface Edition extends ListedEdition {
  host: { kind: Host; url: string }
}

export interface PlaybackResult {
  editions: Edition[]
  unavailable: string[]
}

export interface EpisodeOption {
  edition: ListedEdition
  source: Provider
}

export const Provider = { JKAnime: 'jkanime', FansubsCat: 'fansubscat', ThreeCat: '3cat', Pokemon: 'pokemon' } as const
export type Provider = typeof Provider[keyof typeof Provider]
export const providers = Object.values(Provider)
export const EpisodeGroup = { Subtitled: 'sub', Dubbed: 'dub' } as const
export type EpisodeGroup = typeof EpisodeGroup[keyof typeof EpisodeGroup]
export const Host = { Desu: 'jk-desu', Magi: 'jk-magi', Mega: 'mega', Embed: 'iframe', External: 'external' } as const
export type Host = typeof Host[keyof typeof Host]
export const Audio = { Japanese: 'ja', Spanish: 'es', Catalan: 'ca' } as const

export function groupFor(edition: ListedEdition): EpisodeGroup {
  return edition.audio === Audio.Japanese ? EpisodeGroup.Subtitled : EpisodeGroup.Dubbed
}

export function groupName(group: EpisodeGroup) {
  return group === EpisodeGroup.Subtitled ? t('Japonés con subtítulos', 'Japonès amb subtítols') : t('Doblajes', 'Doblatges')
}

export function validEpisode(value: string) {
  return /^(0|[1-9]\d{0,5})(\.\d{1,3})?$/.test(value)
}

type TrackLanguage = typeof Audio.Spanish | typeof Audio.Catalan
export type Track = `${EpisodeGroup}-${TrackLanguage}`

export function trackName(track: Track) {
  const catalan = trackLanguage(track) === Audio.Catalan
  if (trackGroup(track) === EpisodeGroup.Subtitled) {
    return catalan ? t('Japonés · subtítulos en catalán', 'Japonès · subtítols en català') :
      t('Japonés · subtítulos en español', 'Japonès · subtítols en castellà')
  }
  return catalan ? t('Doblado al catalán', 'Doblat al català') : t('Doblado al español', 'Doblat al castellà')
}

export function trackFor(edition: ListedEdition): Track | undefined {
  if (edition.audio === Audio.Japanese) {
    if (edition.language === Audio.Spanish || edition.language === Audio.Catalan) return `${EpisodeGroup.Subtitled}-${edition.language}`
  }
  if (edition.audio === Audio.Spanish || edition.audio === Audio.Catalan) return `${EpisodeGroup.Dubbed}-${edition.audio}`
}

export function trackLanguage(track: Track) {
  return track.endsWith('-' + Audio.Catalan) ? Audio.Catalan : Audio.Spanish
}

export function trackGroup(track: Track): EpisodeGroup {
  return track.startsWith(EpisodeGroup.Dubbed + '-') ? EpisodeGroup.Dubbed : EpisodeGroup.Subtitled
}

const sourceNames: Record<string, string> = {
  [Provider.JKAnime]: 'JKAnime', [Provider.FansubsCat]: 'Fansubs.cat', [Provider.ThreeCat]: '3Cat', [Provider.Pokemon]: 'Pokémon España',
}

export function sourceName(value: string) {
  return sourceNames[value.toLowerCase()] ?? value
}

export function providerFor(edition: ListedEdition) {
  return providers.find(id => id === edition.provider || sourceName(id) === edition.provider)
}

const playerNames: Partial<Record<Host, string>> = { [Host.Mega]: 'MEGA', [Host.Desu]: 'Desu', [Host.Magi]: 'Magi' }

export function playerName(edition: ListedEdition) {
  if (edition.host.kind === Host.External) {
    return providerFor(edition) === Provider.Pokemon ? 'YouTube' : sourceName(edition.provider)
  }
  return playerNames[edition.host.kind] ?? t('Reproductor integrado', 'Reproductor integrat')
}

export function knownPlayer(edition: ListedEdition) {
  const kind = edition.host?.kind
  return kind === Host.Mega || kind === Host.Embed || kind === Host.External ||
    (edition.provider === Provider.JKAnime && (kind === Host.Desu || kind === Host.Magi))
}

export function canOpen(edition: Edition) {
  const host = edition.host
  if (host?.kind === Host.Desu || host?.kind === Host.Magi) {
    if (edition.provider !== Provider.JKAnime || typeof host.url !== 'string' || host.url.length > 1300) return false
    if (host.kind === Host.Magi) return /^https:\/\/jkanime\.net\/jkplayer\/umv\?e=[\w.-]+&t=[a-fA-F\d]{32}$/.test(host.url)
    return /^https:\/\/jkanime\.net\/jkplayer\/um\?e=[\w.-]+&t=[a-fA-F\d]{32}&op=[A-Za-z0-9+/]{1,126}={0,2}$/.test(host.url)
  }
  if (host?.kind === Host.Mega) return /^https:\/\/mega\.nz\/(file|embed)\/[\w-]{8}#[\w-]{43}$/.test(host.url)
  if (host?.kind === Host.Embed) return /^https:\/\/anime\.fansubs\.cat\/embed\/[1-9]\d*\/?$/.test(host.url)
  if (host?.kind !== Host.External) return false
  return /^https:\/\/www\.3cat\.cat\/(?:3cat|tv3\/sx3)\/[a-z0-9-]+\/video\/[1-9]\d*\/$/.test(host.url) ||
    /^https:\/\/www\.youtube\.com\/watch\?v=[\w-]{11}$/.test(host.url)
}

