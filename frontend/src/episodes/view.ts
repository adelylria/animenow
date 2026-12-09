import { getLocale, t } from '../shared/i18n'
import { LoadState } from '../shared/load-state'
import { pageSize } from '../catalog/catalog'
import { byID, button, creditLink, el } from '../shared/dom'

export interface Episode {
  id: string
  title: string
  number: string
  season: string
  kind: string
  airDate: string
  sourceOrder?: string
}

export interface EpisodePage {
  episodes: Episode[]
  page: number
  total: number
  hasNext: boolean
  message?: string
  messageCa?: string
  url?: string
}

export interface Guide {
  id: string
  name: string
  state: LoadState
  page: number
  result?: EpisodePage
  error?: string
}

const kinds: Record<string, readonly [string, string]> = {
  special: ['Especial', 'Especial'], opening: ['Apertura', 'Obertura'], ending: ['Cierre', 'Tancament'],
  promo: ['Promocional', 'Promocional'], other: ['Otro', 'Altres'], filler: ['Relleno', 'Farciment'], recap: ['Recapitulación', 'Recapitulació'],
}
const dateFormat = {
  es: new Intl.DateTimeFormat('es-ES', { dateStyle: 'medium', timeZone: 'UTC' }),
  ca: new Intl.DateTimeFormat('ca-ES', { dateStyle: 'medium', timeZone: 'UTC' }),
}

function row(episode: Episode) {
  const item = el('li', 'episode-row')
  item.dataset.id = episode.id
  const names = kinds[episode.kind]
  const kind = names && t(...names)
  const number = episode.number ? 'Ep. ' + episode.number : kind ?? t('Episodio', 'Episodi')
  const ordinal = el('span', 'episode-number', number)
  if (episode.season) ordinal.append(el('small', '', 'Temp. ' + episode.season))
  if (episode.sourceOrder && episode.sourceOrder !== episode.number) ordinal.append(el('small', '', t('Orden ', 'Ordre ') + episode.sourceOrder))
  const text = el('div', 'episode-text')
  text.append(el('span', 'episode-title', episode.title || t('Título sin publicar', 'Títol sense publicar')))
  if (episode.number && kind) text.append(el('span', 'episode-kind', kind))
  item.append(ordinal, text)
  if (episode.airDate) {
    const day = episode.airDate.slice(0, 10)
    const parsed = new Date(day + 'T12:00:00Z')
    if (Number.isFinite(parsed.getTime())) {
      const time = el('time', 'episode-date', dateFormat[getLocale()].format(parsed))
      time.dateTime = day
      item.append(time)
    }
  }
  return item
}

function pagination(data: EpisodePage, go: (page: number) => void) {
  const pages = Math.ceil(data.total / pageSize)
  const nav = el('nav', 'episode-pages')
  nav.setAttribute('aria-label', t('Páginas de episodios', 'Pàgines d’episodis'))
  const prev = button('←', () => go(data.page - 1), 'page-step')
  prev.id = 'episode-prev'
  prev.setAttribute('aria-label', t('Página anterior de episodios', 'Pàgina anterior d’episodis'))
  prev.disabled = data.page <= 1
  const next = button('→', () => go(data.page + 1), 'page-step')
  next.id = 'episode-next'
  next.setAttribute('aria-label', t('Página siguiente de episodios', 'Pàgina següent d’episodis'))
  next.disabled = !data.hasNext
  const label = pages > 0 ? t('Página ', 'Pàgina ') + data.page + ' de ' + pages : t('Página ', 'Pàgina ') + data.page
  nav.append(prev, el('span', '', label), next)
  if (pages > 2) {
    const form = el('form')
    form.id = 'episode-jump'
    const field = el('input')
    field.type = 'number'
    field.inputMode = 'numeric'
    field.min = '1'
    field.max = String(pages)
    field.required = true
    field.placeholder = t('N.º', 'Núm.')
    field.setAttribute('aria-label', t('Ir a la página de episodios', 'Ves a la pàgina d’episodis'))
    const submit = el('button', 'page-step', t('Ir', 'Ves-hi'))
    submit.type = 'submit'
    form.append(field, submit)
    form.addEventListener('submit', event => {
      event.preventDefault()
      if (field.checkValidity()) go(field.valueAsNumber)
    })
    nav.append(form)
  }
  return nav
}

function showCredit(guide: Guide) {
  const credit = byID('episode-credit')
  credit.replaceChildren()
  if (guide.id === 'tvmaze') {
    credit.append(creditLink('TVmaze', guide.result?.url || 'https://www.tvmaze.com/'), ' · ',
      creditLink('CC BY-SA', 'https://creativecommons.org/licenses/by-sa/4.0/'))
  } else if (guide.id === 'tmdb') {
    const link = el('a')
    link.href = 'https://www.themoviedb.org/'
    link.target = '_blank'
    link.rel = 'noopener noreferrer'
    const logo = el('img', 'tmdb-logo')
    logo.src = '/vendor/tmdb.svg'
    logo.alt = 'The Movie Database'
    link.append(logo)
    credit.append(el('h3', '', t('Créditos', 'Crèdits')), link,
      el('p', '', 'This product uses the TMDB API but is not endorsed or certified by TMDB.'))
  } else if (guide.result?.url) {
    credit.append(creditLink(t('Ver ficha original', 'Consulta la fitxa original'), guide.result.url))
  }
}

export function showGuide(guide: Guide, go: (n: number) => void) {
  const summary = byID('episode-summary')
  const list = byID('episode-list')
  const actions = byID('episode-actions')
  actions.replaceChildren()
  list.replaceChildren()
  showCredit(guide)
  if (guide.state === LoadState.Error) {
    summary.textContent = guide.error ?? t('No se pudo consultar la guía.', 'No s’ha pogut consultar la guia.')
    actions.append(button(t('Reintentar', 'Torna-ho a provar'), () => go(guide.page)))
    return
  }
  const data = guide.result
  if (guide.state !== LoadState.Ready || !data) {
    summary.textContent = t('Cargando guía…', 'S’està carregant la guia…')
    return
  }
  const unit = data.total === 1 ? t(' episodio', ' episodi') : t(' episodios', ' episodis')
  const count = data.total >= 0 ? data.total.toLocaleString(getLocale()) + unit : t('Episodios', 'Episodis')
  const message = t(data.message ?? '', data.messageCa ?? '')
  summary.textContent = message || (data.episodes.length ? count :
    t('Esta guía no tiene episodios para esta página.', 'Aquesta guia no té episodis en aquesta pàgina.'))
  list.replaceChildren(...data.episodes.map(row))
  if (data.page > 1 || data.hasNext) actions.append(pagination(data, go))
}
