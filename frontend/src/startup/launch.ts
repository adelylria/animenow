function startLaunchMotion(launch: HTMLElement) {
  function afterPaint() {
    let previousFrame: number | undefined
    const deadline = performance.now() + 350
    function next(now: number) {
      if (!launch.isConnected) return
      if (now >= deadline || (previousFrame !== undefined && now - previousFrame < 50)) {
        launch.classList.add('is-animating')
        return
      }
      previousFrame = now
      requestAnimationFrame(next)
    }
    requestAnimationFrame(next)
  }

  if (!globalThis.PerformanceObserver?.supportedEntryTypes?.includes('paint')) {
    afterPaint()
    return
  }
  // WebView2 can drop frames around its first paint on a cold launch.
  // Start the animation together once frames are being delivered regularly.
  const paint = new PerformanceObserver(entries => {
    if (!entries.getEntriesByName('first-contentful-paint').length) return
    paint.disconnect()
    afterPaint()
  })
  paint.observe({ type: 'paint', buffered: true })
}

function decodeForLaunch(image: HTMLImageElement, signal: AbortSignal) {
  if (image.loading === 'lazy') image.loading = 'eager'
  return new Promise<void>(resolve => {
    // A stalled poster gets the same stable fallback as a failed download.
    const timer = setTimeout(unavailable, 12_000)
    function done() {
      clearTimeout(timer)
      signal.removeEventListener('abort', done)
      resolve()
    }
    function unavailable() {
      if (!signal.aborted) image.remove()
      done()
    }
    signal.addEventListener('abort', done, { once: true })
    image.decode().then(done, unavailable)
  })
}

async function prepareVisibleImages(signal: AbortSignal) {
  const prepared = new Set<HTMLImageElement>()
  while (!signal.aborted) {
    await new Promise<void>(resolve => requestAnimationFrame(() => resolve()))
    if (signal.aborted) return
    // Recheck the layout after decoding in case the window was resized.
    const visible = [...document.querySelectorAll<HTMLImageElement>('header img, main img')].filter(image => {
      if (prepared.has(image)) return false
      const box = image.getBoundingClientRect()
      return box.bottom > 0 && box.top < innerHeight && box.right > 0 && box.left < innerWidth
        && box.width > 0 && box.height > 0
    })
    if (!visible.length) return
    await Promise.all(visible.map(image => {
      prepared.add(image)
      return decodeForLaunch(image, signal)
    }))
  }
}

export function prepareLaunch() {
  const launch = document.getElementById('launch')
  if (!launch) return
  const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)')
  if (!reducedMotion.matches) startLaunchMotion(launch)
  launch.classList.add('uses-page-gutter')
  launch.style.setProperty('--launch-gutter', (innerWidth - launch.getBoundingClientRect().width) + 'px')
  const surface = document.querySelectorAll<HTMLElement>('body > header, body > .app-layout')
  for (const area of surface) area.inert = true

  return async (signal: AbortSignal) => {
    await prepareVisibleImages(signal)
    if (signal.aborted) return
    for (const area of surface) area.inert = false
    launch.setAttribute('aria-hidden', 'true')
    launch.classList.add('is-leaving')
    if (reducedMotion.matches) launch.remove()
    else setTimeout(() => launch.remove(), 320)
  }
}
