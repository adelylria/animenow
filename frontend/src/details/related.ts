import { formatAndYear } from '../catalog/catalog'
import { animePath } from '../catalog/identity'
import { getJSON } from '../shared/api'
import { byID, el } from '../shared/dom'
import { t } from '../shared/i18n'

/** Another entry of the franchise, under the ID that opens its ficha. */
export interface RelatedSeries {
  relation: string
  id: string
  title: string
  format?: string
  startDate?: string
}

interface Related {
  entries?: RelatedSeries[]
}

/** The address of another entry's ficha. */
export type FichaLink = (id: string) => string

const Relation = { Prequel: 'prequel', Sequel: 'sequel' } as const

const relationNames = new Map<string, [string, string]>([
  [Relation.Prequel, ['Precuela', 'Preqüela']],
  [Relation.Sequel, ['Secuela', 'Seqüela']],
  ['parent_story', ['Historia principal', 'Història principal']],
  ['full_story', ['Historia completa', 'Història completa']],
  ['side_story', ['Historia paralela', 'Història paral·lela']],
  ['spinoff', ['Spin-off', 'Spin-off']],
  ['alternative_version', ['Versión alternativa', 'Versió alternativa']],
  ['alternative_setting', ['Mismo universo', 'Mateix univers']],
  ['summary', ['Resumen', 'Resum']],
  ['character', ['Mismos personajes', 'Mateixos personatges']],
])

/** The name of a relation. The server files any it does not know as "other". */
function relationName(relation: string) {
  return t(...relationNames.get(relation) ?? ['Otras relaciones', 'Altres relacions'])
}

/** The entries related to a ficha, the closest relations and earliest premieres first. */
export async function getRelated(id: string, signal: AbortSignal) {
  const related = await getJSON<Related>(animePath(id) + '/relacionados', signal)
  return related.entries ?? []
}

function fichaLink(entry: RelatedSeries, href: FichaLink, className: string) {
  const link = el('a', className)
  link.href = href(entry.id)
  link.dataset.nav = ''
  return link
}

/**
 * The prequel or the sequel closest to the open entry: one of its own format
 * when there is one, so a series leads to its next season before its film.
 */
function nearest(entries: RelatedSeries[], relation: string, format: string) {
  const all = entries.filter(entry => entry.relation === relation)
  const own = all.filter(entry => entry.format?.toLowerCase() === format.toLowerCase())
  const choices = own.length ? own : all
  // Entries come by premiere: the latest prequel and the earliest sequel are the closest.
  return relation === Relation.Prequel ? choices.at(-1) : choices[0]
}

function seasonLink(entry: RelatedSeries, href: FichaLink) {
  const sequel = entry.relation === Relation.Sequel
  const link = fichaLink(entry, href, sequel ? 'back-link next-link season-link' : 'back-link season-link')
  const arrow = el('span', '', sequel ? '→' : '←')
  arrow.setAttribute('aria-hidden', 'true')
  const text = el('span')
  text.append(el('span', 'season-relation', relationName(entry.relation) + ':'), ' ', entry.title)
  link.append(...sequel ? [text, arrow] : [arrow, text])
  return link
}

/** Links next to the title to the prequel and the sequel, when the entry has them. */
export function renderSeasonLinks(entries: RelatedSeries[], format: string, href: FichaLink) {
  const nav = byID('detail-seasons')
  const links = [nearest(entries, Relation.Prequel, format), nearest(entries, Relation.Sequel, format)]
    .filter(entry => entry !== undefined).map(entry => seasonLink(entry, href))
  nav.replaceChildren(...links)
  nav.hidden = links.length === 0
}

function relatedItem(entry: RelatedSeries, href: FichaLink) {
  const link = fichaLink(entry, href, 'related-link')
  // The way back focuses the entry the viewer left from.
  link.dataset.id = entry.id
  link.append(el('span', 'related-title', entry.title))
  const meta = formatAndYear({ format: entry.format ?? '', startDate: entry.startDate ?? '' })
  if (meta) link.append(el('span', 'related-meta', meta))
  const item = el('dd')
  item.append(link)
  return item
}

/** Temporadas y relacionados: every related entry under its relation. Says whether there are any. */
export function renderRelated(root: HTMLElement, entries: RelatedSeries[], href: FichaLink) {
  const list = el('dl', 'related-list')
  let relation = ''
  for (const entry of entries) {
    if (entry.relation !== relation) {
      relation = entry.relation
      list.append(el('dt', '', relationName(relation)))
    }
    list.append(relatedItem(entry, href))
  }
  root.replaceChildren(el('h3', 'info-title', t('Temporadas y relacionados', 'Temporades i relacionats')), list)
  return entries.length > 0
}

/** The link of Temporadas y relacionados to the entry with this ID. */
export function relatedLink(id: string) {
  return [...byID('info-related').querySelectorAll<HTMLAnchorElement>('a[data-id]')].find(link => link.dataset.id === id)
}
