function observeJKAnimeVideo(appOrigin) {
  if (location.origin !== 'https://jkanime.net' || Object.is(parent, globalThis) || parent !== top) return

  const videoSelector = {
    '/jkplayer/um': 'video.dplayer-video.dplayer-video-current',
    '/jkplayer/umv': 'video#video.video-js, #video.video-js video',
  }[location.pathname]
  if (!videoSelector) return

  document.addEventListener('ended', event => {
    const video = event.target
    if (event.isTrusted && video instanceof HTMLVideoElement && video.matches(videoSelector) && video.ended) {
      parent.postMessage('animenow:jk-video-ended', appOrigin)
    }
  }, { capture: true })
}
