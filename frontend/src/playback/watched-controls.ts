import { isThreeCatID } from '../catalog/identity'
import { button, el } from '../shared/dom'
import { t } from '../shared/i18n'
import type { WatchedHistory } from './history'

interface WatchedPage {
  series: string
  controls: Map<string, HTMLButtonElement>
}

type HistoryError = 'read' | 'write'

function watchedLabel(number: string, watched?: boolean) {
  return watched
    ? t('Desmarcar como visto el capítulo ', 'Desmarca com a vist el capítol ') + number
    : t('Marcar como visto el capítulo ', 'Marca com a vist el capítol ') + number
}

export function mountWatchedControls(history: WatchedHistory, status: HTMLElement, lifetime: AbortSignal) {
  let visible: WatchedPage | undefined

  function clearStatus(error?: HistoryError) {
    if (error && status.dataset.error !== error) return
    status.replaceChildren()
    delete status.dataset.error
  }

  function refresh() {
    if (!visible) return
    let loaded = true
    for (const [number, control] of visible.controls) {
      const { watched, saving } = history.episode(visible.series, number)
      const label = watchedLabel(number, watched)
      control.title = label
      control.setAttribute('aria-label', label)
      if (watched === undefined) {
        control.removeAttribute('aria-pressed')
        loaded = false
      } else {
        control.setAttribute('aria-pressed', String(watched))
      }
      control.setAttribute('aria-disabled', String(watched === undefined || !!saving))
      control.setAttribute('aria-busy', String(!!saving))
    }
    if (loaded) clearStatus('read')
  }
  history.subscribe(refresh, lifetime)

  function report(page: WatchedPage, error: HistoryError, message: string, retry: () => void, focus?: HTMLButtonElement) {
    if (lifetime.aborted || visible !== page) return
    status.dataset.error = error
    status.replaceChildren(message + ' ', button(t('Reintentar', 'Torna-ho a provar'), () => {
      focus?.focus({ preventScroll: true })
      retry()
    }, 'index-retry index-history-retry'))
  }

  async function load(page: WatchedPage) {
    clearStatus('read')
    try {
      await history.load(page.series, page.controls.keys())
    } catch {
      report(page, 'read', t('No se pudo consultar el historial.', 'No s’ha pogut consultar l’historial.'),
        () => void load(page), page.controls.values().next().value)
    }
  }

  async function save(page: WatchedPage, number: string, watched: boolean) {
    clearStatus('write')
    try {
      await history.update(page.series, number, watched)
    } catch {
      report(page, 'write', t('No se pudo guardar el cambio.', 'No s’ha pogut desar el canvi.'),
        () => void save(page, number, watched), page.controls.get(number))
    }
  }

  function show(publisherId?: string) {
    clearStatus()
    visible = publisherId && (/^[1-9]\d*$/.test(publisherId) || isThreeCatID(publisherId))
      ? { series: publisherId, controls: new Map() } : undefined
    const page = visible
    if (!page) return

    return {
      control(number: string, label: string) {
        const control = button('', () => {
          const { watched, saving } = history.episode(page.series, number)
          if (watched !== undefined && !saving) void save(page, number, !watched)
        }, 'index-number index-watched')
        control.dataset.watchedEpisode = number
        const check = el('span', 'index-watched-check', '✓')
        check.setAttribute('aria-hidden', 'true')
        control.append(el('span', 'index-watched-label', label), check)
        page.controls.set(number, control)
        return control
      },
      load() {
        refresh()
        if (page.controls.size) void load(page)
      },
    }
  }

  return { show }
}
