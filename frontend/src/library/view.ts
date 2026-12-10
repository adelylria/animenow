import { t } from '../shared/i18n'
import { createView, loadView } from '../shared/page'
import { readLibrary } from './api'
import { mountShelves } from './shelves'

/** Mi lista: the episodes in progress and the series the viewer follows. */
export async function mountLibraryView(root: HTMLElement, signal: AbortSignal) {
  const { body } = createView(root, t('Mi lista', 'La meva llista'), 'library-title')
  await loadView(body, signal, {
    loading: t('Cargando tu lista…', 'S’està carregant la teva llista…'),
    failed: t('No se pudo cargar tu lista.', 'No s’ha pogut carregar la teva llista.'),
  }, () => readLibrary(signal), entries => mountShelves(body, entries, signal))
}
