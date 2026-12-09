import { t } from '../shared/i18n'
import { LoadState } from '../shared/load-state'
import { getJSON } from '../shared/api'
import { byID, button } from '../shared/dom'
import { type EpisodePage, type Guide, showGuide } from './view'

interface Source {
  id: string
  name: string
}

export function mountGuides(animeID: string, signal: AbortSignal) {
  const section = byID<HTMLDetailsElement>('episodes')
  section.hidden = false
  section.addEventListener('toggle', openGuides, { signal })
  function openGuides() {
    if (!section.open) return
    section.removeEventListener('toggle', openGuides)
    startGuides(animeID, signal)
  }
}

function startGuides(animeID: string, signal: AbortSignal) {
  const picker = byID('source-picker')
  const discoveryStatus = byID('source-status')
  const base = '/api/anime/' + animeID
  const guides = new Map<string, Guide>()
  const controls = new Map<string, HTMLButtonElement>()
  const kitsu = 'kitsu'
  let selected = kitsu
  let fetchingExtra = 0
  picker.replaceChildren()
  discoveryStatus.hidden = true

  function renderSelected() {
    const guide = guides.get(selected)
    if (!guide) return
    showGuide(guide, page => {
      if (guide.state === LoadState.Loading || (guide.state === LoadState.Ready && guide.page === page)) return
      guide.page = page
      guide.state = LoadState.Queued
      if (guide.id === kitsu) void load(guide)
      else pump()
      controls.get(guide.id)?.focus({ preventScroll: true })
    })
  }

  function updateControl(guide: Guide) {
    const control = controls.get(guide.id)!
    control.dataset.state = guide.state
    control.setAttribute('aria-pressed', String(guide.id === selected))
    control.setAttribute('aria-label', guide.name + (guide.state === LoadState.Error ? t(', consulta fallida', ', ha fallat la consulta') : ''))
  }

  function add(source: Source) {
    if (guides.has(source.id)) return
    const guide: Guide = { ...source, page: 1, state: LoadState.Queued }
    guides.set(source.id, guide)
    const control = button(source.name, () => {
      const previous = guides.get(selected)!
      selected = guide.id
      updateControl(previous)
      updateControl(guide)
      renderSelected()
      pump()
    }, 'guide-button')
    control.dataset.source = source.id
    controls.set(source.id, control)
    updateControl(guide)
    picker.append(control)
  }

  async function load(guide: Guide) {
    guide.state = LoadState.Loading
    updateControl(guide)
    if (guide.id === selected) renderSelected()
    const query = new URLSearchParams({ source: guide.id, page: String(guide.page) })
    try {
      const data = await getJSON<EpisodePage>(base + '/episodes?' + query, signal)
      if (signal.aborted) return
      guide.result = data
      guide.state = LoadState.Ready
    } catch (error) {
      if (signal.aborted) return
      guide.state = LoadState.Error
      guide.error = error instanceof Error && error.message ? error.message : t('No se pudo consultar la guía.', 'No s’ha pogut consultar la guia.')
    }
    updateControl(guide)
    if (guide.id === selected) renderSelected()
  }

  function pump() {
    while (!signal.aborted && fetchingExtra < 2) {
      const current = guides.get(selected)
      const next = current?.state === LoadState.Queued && current.id !== kitsu ? current :
        [...guides.values()].find(guide => guide.id !== kitsu && guide.state === LoadState.Queued)
      if (!next) return
      fetchingExtra++
      void load(next).finally(() => {
        fetchingExtra--
        pump()
      })
    }
  }

  async function discover() {
    discoveryStatus.hidden = true
    try {
      const { sources } = await getJSON<{ sources: Source[] }>(base + '/sources', signal)
      if (signal.aborted) return
      for (const source of sources) add(source)
      pump()
    } catch {
      if (signal.aborted) return
      discoveryStatus.replaceChildren(t('No se pudieron identificar las otras guías. ', 'No s’han pogut identificar les altres guies. '),
        button(t('Reintentar', 'Torna-ho a provar'), () => void discover(), 'subtle-action'))
      discoveryStatus.hidden = false
    }
  }

  add({ id: kitsu, name: 'Kitsu' })
  void load(guides.get(kitsu)!)
  void discover()
}
