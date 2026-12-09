import { getJSON } from '../shared/api'
import { byID, button, creditLink, el } from '../shared/dom'
import { t } from '../shared/i18n'
import type { Synopsis } from './catalog'

export function mountIntroduction(id: string, signal: AbortSignal) {
  const section = byID('intro-es')
  const control = button(t('Leer introducción en español', 'Llegeix la introducció en castellà'), () => void load(), 'subtle-action')
  const result = el('div', 'intro-content')
  result.setAttribute('role', 'status')
  section.replaceChildren(control, result)
  section.hidden = false

  async function load() {
    control.disabled = true
    result.textContent = t('Cargando introducción…', 'S’està carregant la introducció…')
    try {
      const intro = await getJSON<Synopsis>('/api/anime/' + id + '/introduccion', signal)
      if (signal.aborted) return
      control.hidden = true
      if (!intro.text) {
        result.textContent = t('No hay una introducción en español para esta ficha.', 'Aquesta fitxa no té cap introducció en castellà.')
        return
      }
      const credit = el('p', 'source-credit')
      credit.append(creditLink(t('Wikipedia en español', 'Viquipèdia en castellà'), intro.url), ' · ',
        creditLink('CC BY-SA', 'https://creativecommons.org/licenses/by-sa/4.0/'))
      const article = el('p', '', intro.text)
      article.lang = 'es'
      result.replaceChildren(el('h2', '', t('Introducción en español', 'Introducció en castellà')), article, credit)
    } catch (error) {
      if (signal.aborted) return
      control.disabled = false
      control.textContent = t('Reintentar introducción', 'Torna a provar de carregar la introducció')
      result.textContent = error instanceof Error ? error.message : t('No se pudo cargar la introducción.', 'No s’ha pogut carregar la introducció.')
    }
  }
}
