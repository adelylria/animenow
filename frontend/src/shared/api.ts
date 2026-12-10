import { getLocale, t } from './i18n'

// Keep recently rendered pages for navigation. The Go client owns the upstream
// cache, rate limits and request coalescing for every provider.
const recent = new Map<string, { value: unknown; expires: number }>()

function unreachable(signal?: AbortSignal) {
  return (): never => {
    signal?.throwIfAborted()
    throw new Error(t('No se pudo conectar con la aplicación.', 'No s’ha pogut connectar amb l’aplicació.'))
  }
}

async function failure(response: Response) {
  const body = await response.json().catch(() => undefined)
  const message = getLocale() === 'ca' ? body?.errorCa : body?.error
  if (typeof message === 'string') return new Error(message)
  if (response.status === 429) return new Error(t('La fuente ha limitado las consultas. Inténtalo más tarde.', 'La font ha limitat les consultes. Torna-ho a provar més tard.'))
  return new Error(t('No se pudo completar la consulta', 'No s’ha pogut completar la consulta') + ' (' + response.status + ').')
}

export async function getJSON<T>(path: string, signal: AbortSignal, cacheWhen?: (value: T) => boolean): Promise<T> {
  signal.throwIfAborted()
  const hit = recent.get(path)
  if (hit && hit.expires > Date.now()) return hit.value as T
  recent.delete(path)
  const response = await fetch(path, { signal }).catch(unreachable(signal))
  if (!response.ok) throw await failure(response)
  const value: T = await response.json()
  signal.throwIfAborted()
  if (!cacheWhen || cacheWhen(value)) recent.set(path, { value, expires: Date.now() + 60_000 })
  if (recent.size > 64) recent.delete(recent.keys().next().value!)
  return value
}

/** Sends a change to the app's own API. keepalive lets it finish while the page closes. */
export async function sendJSON(path: string, body: unknown, options: { signal?: AbortSignal; keepalive?: boolean } = {}) {
  const response = await fetch(path, {
    method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), ...options,
  }).catch(unreachable(options.signal))
  if (!response.ok) throw await failure(response)
}
