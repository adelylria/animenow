import '../../styles/library.css'
import { button, el } from '../shared/dom'
import { t } from '../shared/i18n'
import { readLibrary, setFollowing } from './api'
import type { SeriesContext } from './series'

/** Shows whether the publisher's series is in Mi lista and lets the viewer change it. */
export async function mountFollow(parent: HTMLElement, context: SeriesContext, series: string, signal: AbortSignal) {
  let following: boolean
  try {
    following = (await readLibrary(signal)).some(entry => entry.series === series && entry.following)
  } catch {
    // Without the library the choice cannot be shown or saved.
    return
  }
  if (signal.aborted) return

  const star = el('span', 'follow-star')
  star.setAttribute('aria-hidden', 'true')
  const label = el('span')
  const toggle = button('', () => void change(), 'follow-action')
  toggle.append(star, label)
  const status = el('output', 'follow-status')

  function render() {
    star.textContent = following ? '★' : '☆'
    label.textContent = following ? t('Siguiendo', 'Seguint') : t('Seguir', 'Segueix')
    toggle.title = following ? t('Quitar de Mi lista', 'Treu de La meva llista') : t('Añadir a Mi lista', 'Afegeix a La meva llista')
    toggle.dataset.following = String(following)
  }

  async function change() {
    if (toggle.getAttribute('aria-busy') === 'true') return
    toggle.setAttribute('aria-busy', 'true')
    try {
      await setFollowing(() => context.snapshot(series), !following)
      if (signal.aborted) return
      following = !following
      render()
      status.textContent = following ? t('Añadida a Mi lista.', 'Afegida a La meva llista.') : t('Quitada de Mi lista.', 'Treta de La meva llista.')
    } catch (error) {
      if (!signal.aborted) status.textContent = error instanceof Error ? error.message : t('No se pudo guardar el cambio.', 'No s’ha pogut desar el canvi.')
    } finally {
      toggle.removeAttribute('aria-busy')
    }
  }

  render()
  parent.replaceChildren(toggle, status)
  parent.hidden = false
}
