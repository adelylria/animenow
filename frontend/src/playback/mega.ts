import { t } from '../shared/i18n'

// register() can itself stall before the WebView publishes an installing worker.
function controllerFor(streams: ServiceWorkerContainer, signal: AbortSignal): Promise<ServiceWorker> {
  signal.throwIfAborted()
  if (streams.controller) return Promise.resolve(streams.controller)
  return new Promise((resolve, reject) => {
    function clean() {
      signal.removeEventListener('abort', cancel)
      streams.removeEventListener('controllerchange', controlled)
    }
    function cancel() {
      clean()
      reject(signal.reason)
    }
    function controlled() {
      if (!streams.controller) return
      clean()
      resolve(streams.controller)
    }
    streams.addEventListener('controllerchange', controlled)
    signal.addEventListener('abort', cancel, { once: true })
    void streams.register('/sw.js', { scope: '/' }).then(controlled).catch(() => {
      clean()
      reject(new Error(t('No se pudo registrar el servicio local de vídeo.', 'No s’ha pogut registrar el servei local de vídeo.')))
    })
  })
}

function openSession(worker: ServiceWorker, token: string, publicURL: string, signal: AbortSignal): Promise<void> {
  signal.throwIfAborted()
  const { port1, port2 } = new MessageChannel()
  return new Promise((resolve, reject) => {
    function finish() {
      port1.close()
      signal.removeEventListener('abort', cancel)
    }
    function cancel() {
      finish()
      reject(signal.reason)
    }
    port1.onmessage = ({ data }) => {
      finish()
      if (data?.size > 0) resolve()
      else reject(new Error(t(data?.error || 'MEGA no ha devuelto el vídeo.', 'MEGA no ha retornat el vídeo.')))
    }
    signal.addEventListener('abort', cancel, { once: true })
    try {
      worker.postMessage({ type: 'stream-open', token, publicURL }, [port2])
    } catch (error) {
      finish()
      reject(error)
    }
  })
}

export async function megaStream(publicURL: string, signal: AbortSignal): Promise<string> {
  const streams = navigator.serviceWorker
  if (!streams) throw new Error(t('El reproductor de MEGA no está disponible en este navegador.', 'El reproductor de MEGA no està disponible en aquest navegador.'))
  let worker: ServiceWorker
  const activation = AbortSignal.timeout(12_000)
  try {
    worker = await controllerFor(streams, AbortSignal.any([signal, activation]))
  } catch (error) {
    if (activation.aborted) throw new Error(t('El servicio de vídeo no se ha activado en esta ventana. Vuelve a seleccionar el reproductor.', 'El servei de vídeo no s’ha activat en aquesta finestra. Torna a seleccionar el reproductor.'))
    throw error
  }
  const token = crypto.randomUUID()
  function recover(event: MessageEvent) {
    if (event.origin !== location.origin || event.source !== streams.controller ||
        event.data?.type !== 'stream-recover' || event.data.token !== token) return
    const port = event.ports[0]
    port?.postMessage({ publicURL })
    port?.close()
  }
  function close() {
    streams.removeEventListener('message', recover)
    signal.removeEventListener('abort', close)
    streams.controller?.postMessage({ type: 'stream-close', token })
  }
  streams.addEventListener('message', recover)
  signal.addEventListener('abort', close, { once: true })
  const timeout = AbortSignal.timeout(25_000)
  try {
    await openSession(worker, token, publicURL, AbortSignal.any([signal, timeout]))
    return '/stream/' + token
  } catch (error) {
    close()
    if (timeout.aborted) throw new Error(t('MEGA ha tardado demasiado en responder.', 'MEGA ha trigat massa a respondre.'))
    throw error
  }
}
