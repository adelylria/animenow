// Keep recently rendered pages for navigation. The Go client owns the upstream
// cache, rate limits and request coalescing for every provider.
const recent = new Map<string, { value: unknown; expires: number }>()

export async function getJSON<T>(path: string, signal: AbortSignal, cacheWhen?: (value: T) => boolean): Promise<T> {
  signal.throwIfAborted()
  const hit = recent.get(path)
  if (hit && hit.expires > Date.now()) return hit.value as T
  recent.delete(path)
  const response = await fetch(path, { signal }).catch(() => {
    signal.throwIfAborted()
    throw new Error(t('No se pudo conectar con la aplicación.', 'No s’ha pogut connectar amb l’aplicació.'))
  })
  if (!response.ok) {
    const body = await response.json().catch(() => undefined)
    const message = getLocale() === 'ca' ? body?.errorCa : body?.error
    if (typeof message === 'string') throw new Error(message)
    if (response.status === 429) throw new Error(t('La fuente ha limitado las consultas. Inténtalo más tarde.', 'La font ha limitat les consultes. Torna-ho a provar més tard.'))
    throw new Error(t('No se pudo completar la consulta', 'No s’ha pogut completar la consulta') + ' (' + response.status + ').')
  }
  const value: T = await response.json()
  signal.throwIfAborted()
  if (!cacheWhen || cacheWhen(value)) recent.set(path, { value, expires: Date.now() + 60_000 })
  if (recent.size > 64) recent.delete(recent.keys().next().value!)
  return value
}
import { getLocale, t } from './i18n'

