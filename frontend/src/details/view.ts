import '../../styles/details.css'
import { byID } from '../shared/dom'
import { t } from '../shared/i18n'
import { loadView, type LoadMessages } from '../shared/page'
import { mountCharacters } from './characters'
import { getInfo, renderFacts } from './facts'
import { getRelated, renderRelated, renderSeasonLinks, type FichaLink } from './related'

export interface DetailsOptions {
  /** The open entry's format, to choose its prequel and sequel. */
  format: string
  href: FichaLink
}

/** Empties what mountDetails fills, before another ficha opens. */
export function resetDetails() {
  for (const id of ['detail-seasons', 'info-related', 'info-facts', 'characters-body']) byID(id).replaceChildren()
  for (const id of ['detail-seasons', 'detail-info', 'detail-characters']) byID(id).hidden = true
}

/**
 * Loads a part of Información. The part shows once it has something to show,
 * a failure included, and Información shows while either part does.
 */
function loadPart<T>(part: HTMLElement, signal: AbortSignal, messages: LoadMessages, read: () => Promise<T>,
  render: (part: HTMLElement, result: T) => boolean) {
  const section = byID('detail-info')
  const show = (visible: boolean) => {
    part.hidden = !visible
    section.hidden = [...section.querySelectorAll<HTMLElement>('.info-part')].every(each => each.hidden)
  }
  part.hidden = true
  return loadView(part, signal, messages, () => read().catch((error: unknown) => {
    if (!signal.aborted) show(true)
    throw error
  }), result => show(render(part, result)))
}

/**
 * Información: the entries related to the open one, with its prequel and
 * sequel next to the title, and the publisher's facts. Personajes follows when
 * the publisher lists the series. Resolves once both parts have loaded or failed.
 */
export async function mountDetails(id: string, options: DetailsOptions, signal: AbortSignal) {
  await Promise.all([
    loadPart(byID('info-related'), signal, {
      loading: t('Cargando temporadas y relacionados…', 'S’estan carregant les temporades i els relacionats…'),
      failed: t('No se pudieron cargar las temporadas y relacionados.', 'No s’han pogut carregar les temporades i els relacionats.'),
    }, () => getRelated(id, signal), (part, entries) => {
      renderSeasonLinks(entries, options.format, options.href)
      return renderRelated(part, entries, options.href)
    }),
    loadPart(byID('info-facts'), signal, {
      loading: t('Cargando detalles…', 'S’estan carregant els detalls…'),
      failed: t('No se pudieron cargar los detalles.', 'No s’han pogut carregar els detalls.'),
    }, () => getInfo(id, signal), (part, info) => {
      if (info.url) mountCharacters(id, signal)
      return renderFacts(part, info)
    }),
  ])
}
