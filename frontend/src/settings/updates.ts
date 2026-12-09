import { version } from '../../package.json'
import { el } from '../shared/dom'
import { t } from '../shared/i18n'

interface UpdateStatus {
  currentVersion: string
  latestVersion?: string
  supported: boolean
  available: boolean
}

type Phase = 'idle' | 'checking' | 'up-to-date' | 'available' | 'installing' | 'restarting' |
  'restart-timeout' | 'check-error' | 'install-error'

const endpoint = '/api/updates'
const changes = new EventTarget()
let status: UpdateStatus | undefined
let phase: Phase = 'idle'

async function requestStatus(url: string): Promise<UpdateStatus> {
  const response = await fetch(url)
  if (!response.ok) throw new Error('Could not read the app version')
  return response.json() as Promise<UpdateStatus>
}

const current = () => requestStatus(endpoint).then(value => {
  status ??= value
})

function setPhase(value: Phase) {
  phase = value
  changes.dispatchEvent(new Event('change'))
}

async function check() {
  setPhase('checking')
  try {
    status = await requestStatus(endpoint + '/latest')
    setPhase(status.available ? 'available' : 'up-to-date')
  } catch {
    setPhase('check-error')
  }
}

async function install(target: string) {
  setPhase('installing')
  try {
    const response = await fetch(endpoint + '/install', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ version: target }),
    })
    if (response.status !== 202) throw new Error('Could not apply the update')
    setPhase('restarting')
    await watchRestart()
  } catch {
    setPhase('install-error')
  }
}

async function watchRestart() {
  for (let attempt = 0; attempt < 22; attempt++) {
    await new Promise(resolve => setTimeout(resolve, 2000))
    try {
      const response = await fetch(endpoint + '/install')
      if (!response.ok) return
      const result = await response.json() as { failed: boolean }
      if (result.failed) {
        setPhase('install-error')
        return
      }
    } catch {
      // The local server closes during a successful restart.
      return
    }
  }
  setPhase('restart-timeout')
}

function message() {
  switch (phase) {
    case 'checking': return t('Buscando actualizaciones…', 'S’estan cercant actualitzacions…')
    case 'up-to-date': return t('Tienes la última versión.', 'Tens la darrera versió.')
    case 'available': return t(`Versión ${status?.latestVersion} disponible.`, `Versió ${status?.latestVersion} disponible.`)
    case 'installing': return t('Descargando y verificando la actualización…', 'S’està baixant i verificant l’actualització…')
    case 'restarting': return t('Reiniciando animenow…', 'S’està reiniciant animenow…')
    case 'restart-timeout': return t(
      'Cierra y vuelve a abrir animenow para comprobar la actualización.',
      'Tanca i torna a obrir animenow per comprovar l’actualització.',
    )
    case 'check-error': return t('No se pudieron comprobar las actualizaciones.', 'No s’han pogut comprovar les actualitzacions.')
    case 'install-error': return t('No se pudo aplicar la actualización. Vuelve a buscarla e inténtalo de nuevo.', 'No s’ha pogut aplicar l’actualització. Torna-la a cercar i prova-ho de nou.')
    default: return ''
  }
}

export function renderUpdates(signal: AbortSignal) {
  const root = el('div', 'settings-updates')
  const label = el('p', 'settings-version')
  const button = el('button', 'settings-update-button')
  button.type = 'button'
  const notice = el('p', 'settings-update-status')
  notice.setAttribute('role', 'status')
  const controls = el('div', 'settings-update-controls')
  controls.append(button, notice)
  root.append(label, controls)

  function draw() {
    label.textContent = t('Versión ', 'Versió ') + (status?.currentVersion || version)
    controls.hidden = !status?.supported
    button.disabled = phase === 'checking' || phase === 'installing' || phase === 'restarting' || phase === 'restart-timeout'
    button.textContent = phase === 'available'
      ? t('Instalar y reiniciar', 'Instal·la i reinicia')
      : t('Buscar actualizaciones', 'Cerca actualitzacions')
    notice.textContent = message()
  }

  button.addEventListener('click', () => {
    if (phase === 'available' && status?.latestVersion) void install(status.latestVersion)
    else void check()
  })
  changes.addEventListener('change', draw, { signal })
  draw()
  if (!status) {
    void current().then(() => changes.dispatchEvent(new Event('change'))).catch(() => {
      // The bundled version label remains available if the local API is unavailable.
    })
  }
  return root
}
