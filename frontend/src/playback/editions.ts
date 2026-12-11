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
  pageUrl?: string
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
export const Host = {
  Desu: 'jk-desu', Magi: 'jk-magi', Tengu: 'jk-tengu', Mega: 'mega', Embed: 'iframe', External: 'external',
  ThreeCatEmbed: '3cat-embed', YouTubeEmbed: 'youtube-embed',
} as const
export type Host = typeof Host[keyof typeof Host]
type JKPlayer = typeof Host.Desu | typeof Host.Magi | typeof Host.Tengu

// JKAnime's own players and the only addresses the app embeds for each one.
const jkPlayers: Record<JKPlayer, { name: string; url: RegExp }> = {
  [Host.Desu]: { name: 'Desu', url: /^https:\/\/jkanime\.net\/jkplayer\/um\?e=[\w.-]+&t=[a-fA-F\d]{32}&op=[A-Za-z0-9+/]{1,126}={0,2}$/ },
  [Host.Magi]: { name: 'Magi', url: /^https:\/\/jkanime\.net\/jkplayer\/umv\?e=[\w.-]+&t=[a-fA-F\d]{32}$/ },
  [Host.Tengu]: {
    name: 'Tengu',
    url: /^https:\/\/jkanime\.net\/jkplayer\/tengu\?u=[A-Za-z0-9+/]{1,300}={0,2}&t=[a-fA-F\d]{32}&op=[A-Za-z0-9+/]{1,126}={0,2}$/,
  },
}

export function isJKPlayer(kind?: Host): kind is JKPlayer {
  return kind !== undefined && Object.hasOwn(jkPlayers, kind)
}
// Spanish is Spain's Castilian; JKAnime's Latin American dubs use es-419.
export const Audio = { Japanese: 'ja', Spanish: 'es', Catalan: 'ca', LatinSpanish: 'es-419' } as const

export function groupFor(edition: ListedEdition): EpisodeGroup {
  return edition.audio === Audio.Japanese ? EpisodeGroup.Subtitled : EpisodeGroup.Dubbed
}

export function groupName(group: EpisodeGroup) {
  return group === EpisodeGroup.Subtitled ? t('Japonés con subtítulos', 'Japonès amb subtítols') : t('Doblajes', 'Doblatges')
}

export function validEpisode(value: string) {
  return /^(0|[1-9]\d{0,5})(\.\d{1,3})?$/.test(value)
}

type SubtitleLanguage = typeof Audio.Spanish | typeof Audio.Catalan
type DubLanguage = SubtitleLanguage | typeof Audio.LatinSpanish
export type Track = `${typeof EpisodeGroup.Subtitled}-${SubtitleLanguage}` | `${typeof EpisodeGroup.Dubbed}-${DubLanguage}`

export function trackName(track: Track) {
  const language = trackLanguage(track)
  if (trackGroup(track) === EpisodeGroup.Subtitled) {
    return language === Audio.Catalan ? t('Japonés · subtítulos en catalán', 'Japonès · subtítols en català') :
      t('Japonés · subtítulos en español', 'Japonès · subtítols en castellà')
  }
  if (language === Audio.Catalan) return t('Doblado al catalán', 'Doblat al català')
  if (language === Audio.LatinSpanish) return t('Doblado al español latino', 'Doblat a l’espanyol llatinoamericà')
  return t('Doblado al castellano', 'Doblat al castellà')
}

export function trackFor(edition: ListedEdition): Track | undefined {
  if (edition.audio === Audio.Japanese) {
    if (edition.language === Audio.Spanish || edition.language === Audio.Catalan) return `${EpisodeGroup.Subtitled}-${edition.language}`
  }
  if (edition.language !== '') return
  if (edition.audio === Audio.Spanish || edition.audio === Audio.Catalan || edition.audio === Audio.LatinSpanish) {
    return `${EpisodeGroup.Dubbed}-${edition.audio}`
  }
}

export function trackLanguage(track: Track) {
  return track.slice(track.indexOf('-') + 1) as DubLanguage
}

// Castilian first: a Latin American dub is offered only as an alternative.
const trackPriority: DubLanguage[] = [Audio.Spanish, Audio.Catalan, Audio.LatinSpanish]

export function trackOrder(track: Track) {
  return trackPriority.indexOf(trackLanguage(track))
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

export function playerName(edition: ListedEdition) {
  const kind = edition.host.kind
  if (kind === Host.ThreeCatEmbed) return sourceName(Provider.ThreeCat)
  if (kind === Host.YouTubeEmbed || youtubeVideoID(edition)) return 'YouTube'
  if (kind === Host.External) {
    return providerFor(edition) === Provider.Pokemon ? 'YouTube' : sourceName(edition.provider)
  }
  if (kind === Host.Mega) return 'MEGA'
  return isJKPlayer(kind) ? jkPlayers[kind].name : t('Reproductor integrado', 'Reproductor integrat')
}

export function knownPlayer(edition: ListedEdition) {
  const kind = edition.host?.kind
  if (providerFor(edition) === Provider.ThreeCat || providerFor(edition) === Provider.Pokemon) return kind === Host.External
  return kind === Host.Mega || kind === Host.Embed || kind === Host.External ||
    (edition.provider === Provider.JKAnime && isJKPlayer(kind))
}

const threeCatPage = /^https:\/\/www\.3cat\.cat\/(?:3cat|tv3\/sx3)\/[a-z0-9-]+\/video\/([1-9]\d*)\/$/
const threeCatFrame = /^https:\/\/www\.3cat\.cat\/video\/embed\/[a-z0-9]+(?:-[a-z0-9]+)*\/([1-9]\d*)\/$/
// Editions uploaded by each publisher's YouTube channel, with the dub it carries.
// Pokémon España is absent on purpose: its videos refuse the app's embed (error 150).
const youtubeEditions: Partial<Record<Provider, { id: RegExp; audio: string }>> = {
  [Provider.ThreeCat]: { id: /^3cat-youtube-([\w-]{11})$/, audio: Audio.Catalan },
}
const youtubePage = /^https:\/\/www\.youtube\.com\/watch\?v=([\w-]{11})$/
const youtubeWatch = 'https://www.youtube.com/watch?v='

export function isOfficialEmbed(kind?: Host) {
  return kind === Host.ThreeCatEmbed || kind === Host.YouTubeEmbed
}

/** Players that report their position, so the app can resume them. */
export function reportsProgress(kind: Host) {
  return kind === Host.Mega || kind === Host.YouTubeEmbed || isJKPlayer(kind)
}

function youtubeVideoID(edition: ListedEdition) {
  const source = providerFor(edition)
  const channel = source && youtubeEditions[source]
  const match = channel?.id.exec(edition.id)
  if (match?.[0] === edition.id && edition.audio === channel!.audio) return match[1]
}

// SX3 uploads are listed as their watch page and switch to the YouTube player
// only once the selected episode is verified.
export function mayPlayInApp(edition: ListedEdition) {
  return providerFor(edition) === Provider.ThreeCat && youtubeVideoID(edition) !== undefined
}

function canEmbedThreeCat(edition: Edition) {
  const { pageUrl, host: { url } } = edition
  if (edition.provider !== Provider.ThreeCat || edition.audio !== Audio.Catalan || edition.language !== '' ||
      typeof pageUrl !== 'string' || typeof url !== 'string') return false
  const page = threeCatPage.exec(pageUrl)
  const frame = threeCatFrame.exec(url)
  return page?.[0] === pageUrl && frame?.[0] === url &&
    page[1] === frame[1] && edition.id === Provider.ThreeCat + '-' + page[1]
}

function canEmbedYouTube(edition: Edition) {
  const id = youtubeVideoID(edition)
  return id !== undefined && edition.language === '' &&
    edition.pageUrl === youtubeWatch + id &&
    edition.host.url === 'https://www.youtube.com/embed/' + id
}

export function canOpen(edition: Edition) {
  const host = edition.host
  if (isJKPlayer(host?.kind)) {
    return edition.provider === Provider.JKAnime && typeof host.url === 'string' && host.url.length <= 1300 &&
      jkPlayers[host.kind].url.test(host.url)
  }
  if (host?.kind === Host.Mega) return /^https:\/\/mega\.nz\/(file|embed)\/[\w-]{8}#[\w-]{43}$/.test(host.url)
  if (host?.kind === Host.Embed) return /^https:\/\/anime\.fansubs\.cat\/embed\/[1-9]\d*\/?$/.test(host.url)
  if (host?.kind === Host.ThreeCatEmbed) return canEmbedThreeCat(edition)
  if (host?.kind === Host.YouTubeEmbed) return canEmbedYouTube(edition)
  if (host?.kind !== Host.External) return false
  const youtubeID = youtubeVideoID(edition)
  if (youtubeID) return host.url === youtubeWatch + youtubeID
  return threeCatPage.test(host.url) || youtubePage.test(host.url)
}

