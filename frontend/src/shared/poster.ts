import { el } from './dom'
import { t } from './i18n'

/** An image in the shape of a cover. missing names what shows when there is none. */
export function poster(address: string | undefined, alt = '', loading: HTMLImageElement['loading'] = 'lazy',
  missing = t('Sin portada', 'Sense portada')) {
  const frame = el('span', 'cover')
  const fallback = el('span', 'cover-fallback', missing)
  if (!alt) fallback.setAttribute('aria-hidden', 'true')
  frame.append(fallback)
  if (!address) return frame

  const image = el('img')
  image.alt = alt
  image.loading = loading
  image.decoding = 'async'
  image.addEventListener('error', () => image.remove(), { once: true })
  image.src = address
  frame.append(image)
  return frame
}
