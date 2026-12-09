// This page only runs in the hidden WebView on Windows. The alternate
// loopback host lets WebView2 finish a registration that is stuck pending.
const serviceWorker = navigator.serviceWorker
if (serviceWorker && !serviceWorker.controller && !new URLSearchParams(location.search).has('ready')) {
  const activation = new URL('/activar', location.origin)
  activation.hostname = 'localhost'
  const handoff = setTimeout(() => location.replace(activation.href), 1500)
  serviceWorker.addEventListener('controllerchange', () => clearTimeout(handoff), { once: true })
  try {
    await serviceWorker.register('/sw.js', { scope: '/' })
  } catch {
    clearTimeout(handoff)
  }
}
