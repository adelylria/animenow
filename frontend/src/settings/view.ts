import '../../styles/settings.css'
import { creditLink, el } from '../shared/dom'
import { t } from '../shared/i18n'
import { renderUpdates } from './updates'

type ProviderInfo = {
  name: string
  url: string
  description: [spanish: string, catalan: string]
}

const primarySources: ProviderInfo[] = [
  {
    name: 'Kitsu',
    url: 'https://kitsu.app/',
    description: [
      'Búsqueda, títulos, portadas y fichas del directorio, con sus temporadas y relacionados. También aporta su propia guía de episodios.',
      'Cerca, títols, portades i fitxes del directori, amb les seves temporades i relacionats. També aporta la seva pròpia guia d’episodis.',
    ],
  },
  {
    name: 'JKAnime',
    url: 'https://jkanime.net/',
    description: [
      'Programación, horario, capítulos, sinopsis en español, datos de cada serie y sus personajes. Ofrece los reproductores Desu, Magi, Tengu y MEGA según el episodio.',
      'Programació, horari, capítols, sinopsis en castellà, dades de cada sèrie i els seus personatges. Ofereix els reproductors Desu, Magi, Tengu i MEGA segons l’episodi.',
    ],
  },
]

const playbackSources: ProviderInfo[] = [
  {
    name: 'Fansubs.cat',
    url: 'https://anime.fansubs.cat/',
    description: [
      'Versiones con subtítulos o doblaje en catalán según el grupo y el episodio.',
      'Versions amb subtítols o doblatge en català segons el grup i l’episodi.',
    ],
  },
  {
    name: '3Cat / SX3',
    url: 'https://www.3cat.cat/tv3/sx3/',
    description: [
      'Ficha oficial de Valentina de Montblanc y episodios en catalán. El reproductor de YouTube está disponible cuando SX3 permite insertar el vídeo.',
      'Fitxa oficial de Valentina de Montblanc i episodis en català. El reproductor de YouTube està disponible quan SX3 permet inserir el vídeo.',
    ],
  },
  {
    name: 'Pokémon España',
    url: 'https://www.youtube.com/channel/UCp6YQGlRtUGKGJPxX-en6mw',
    description: [
      'Episodios en español enlazados con el canal oficial de YouTube.',
      'Episodis en castellà enllaçats amb el canal oficial de YouTube.',
    ],
  },
]

const guideSources: ProviderInfo[] = [
  {
    name: 'TVmaze',
    url: 'https://www.tvmaze.com/',
    description: [
      'Títulos y numeración de temporadas, episodios y especiales.',
      'Títols i numeració de temporades, episodis i especials.',
    ],
  },
  {
    name: 'Bangumi',
    url: 'https://bgm.tv/',
    description: [
      'Guías con el orden de episodios, especiales y extras.',
      'Guies amb l’ordre dels episodis, els especials i els extres.',
    ],
  },
  {
    name: 'Tenrai · MyAnimeList',
    url: 'https://api.tenrai.org/documentation',
    description: [
      'Tenrai ofrece los títulos y la numeración de los episodios de MyAnimeList.',
      'Tenrai ofereix els títols i la numeració dels episodis de MyAnimeList.',
    ],
  },
  {
    name: 'TMDB',
    url: 'https://www.themoviedb.org/',
    description: [
      'Guía de temporadas y episodios disponible si la app tiene un token de lectura configurado.',
      'Guia de temporades i episodis disponible si l’aplicació té un testimoni d’accés de lectura configurat.',
    ],
  },
  {
    name: 'Wikidata',
    url: 'https://www.wikidata.org/wiki/Wikidata:Main_Page',
    description: [
      'Ayuda a identificar la misma adaptación entre fuentes.',
      'Ajuda a identificar la mateixa adaptació entre fonts.',
    ],
  },
  {
    name: 'Wikipedia',
    url: 'https://es.wikipedia.org/',
    description: [
      'Introducción en español cuando la ficha ofrece ese enlace y hay un artículo asociado.',
      'Introducció en castellà quan la fitxa ofereix aquest enllaç i hi ha un article associat.',
    ],
  },
]

function renderProvider({ name, url, description }: ProviderInfo) {
  const item = el('li', 'settings-provider')
  const heading = el('h3', 'settings-provider-name')
  const link = creditLink(name, url)
  if (link instanceof HTMLAnchorElement) {
    const arrow = el('span', 'settings-external', '↗')
    arrow.setAttribute('aria-hidden', 'true')
    link.append(arrow)
  }
  heading.append(link)
  item.append(heading, el('p', 'settings-provider-description', t(...description)))
  return item
}

function renderGroup(title: string, providers: ProviderInfo[], description?: string) {
  const section = el('section', 'settings-group')
  section.append(el('h2', 'settings-group-title', title))
  if (description) section.append(el('p', 'settings-group-description', description))
  const list = el('ul', 'settings-provider-list')
  list.append(...providers.map(renderProvider))
  section.append(list)
  return section
}

function renderVisualCredits() {
  const section = el('section', 'settings-group settings-credits')
  section.id = 'visual-credits'
  const title = el('h2', 'settings-group-title', t('Créditos visuales', 'Crèdits visuals'))
  title.id = 'visual-credits-title'
  section.setAttribute('aria-labelledby', title.id)
  const images = el('p', 'settings-credits-text', t(
    'El gato del logotipo y la ilustración de azoteas del buscador se generaron con IA mediante ImageGen.',
    'El gat del logotip i la il·lustració de terrats del cercador es van generar amb IA mitjançant ImageGen.',
  ))
  const reference = el('p', 'settings-credits-text', t(
    'La pantalla de carga reutiliza el gato y toma como referencia visual el logotipo de AnimeFLV.',
    'La pantalla de càrrega reutilitza el gat i pren com a referència visual el logotip d’AnimeFLV.',
  ))
  section.append(title, images, reference)
  return section
}

export function renderSettings(root: HTMLElement, signal: AbortSignal) {
  const view = el('div', 'settings-page')
  const header = el('header', 'settings-heading')
  const heading = el('h1', '', t('Ajustes', 'Configuració'))
  heading.id = 'settings-title'
  heading.tabIndex = -1
  const info = el('div', 'settings-info')
  info.append(
    el('h2', 'settings-group-title', t('Información de la app', 'Informació de l’aplicació')),
    el('p', 'settings-intro', t('animenow es un catálogo personal de anime para escritorio.', 'animenow és un catàleg personal d’anime per a escriptori.')),
    renderUpdates(signal),
  )
  header.append(heading, info)

  const primary = renderGroup(t('Fuentes principales', 'Fonts principals'), primarySources)
  primary.classList.add('settings-primary')
  const details = el('div', 'settings-details')
  details.append(
    renderGroup(t('Reproducción', 'Reproducció'), playbackSources, t(
      'La disponibilidad depende de la serie y del episodio.',
      'La disponibilitat depèn de la sèrie i de l’episodi.',
    )),
    renderGroup(t('Guías y referencias', 'Guies i referències'), guideSources, t(
      'Se consultan cuando hay una correspondencia para la obra o seleccionas la introducción.',
      'Es consulten quan hi ha una correspondència per a l’obra o selecciones la introducció.',
    )),
  )
  view.append(header, renderVisualCredits(), primary, details)
  root.replaceChildren(view)
}
