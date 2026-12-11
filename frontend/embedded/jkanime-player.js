// animenow adds this script to every document of its window. In JKAnime's own
// players it reports the video's playback to the app and lets the app move to
// a saved position. It never runs in any other page.
function observeJKAnimeVideo(appOrigin) {
  if (location.origin !== 'https://jkanime.net' || Object.is(parent, globalThis) || parent !== top) return

  const videoSelector = {
    '/jkplayer/um': 'video.dplayer-video.dplayer-video-current',
    '/jkplayer/umv': 'video#video.video-js, #video.video-js video',
    // Tengu plays in the same DPlayer as Desu once its copy is ready.
    '/jkplayer/tengu': 'video.dplayer-video.dplayer-video-current',
  }[location.pathname]
  if (!videoSelector) return

  const prefix = 'animenow:jk-'
  let reported = Number.NaN

  function report(type, video) {
    parent.postMessage({ type: prefix + type, time: video.currentTime, duration: video.duration }, appOrigin)
  }

  // Media events do not bubble, but the document sees them while capturing.
  function observe(type, handle) {
    document.addEventListener(type, event => {
      const video = event.target
      if (event.isTrusted && video instanceof HTMLVideoElement && video.matches(videoSelector)) handle(video)
    }, { capture: true })
  }

  observe('loadedmetadata', video => report('ready', video))
  observe('timeupdate', video => {
    // About once per second of video is enough to resume later.
    if (Math.abs(video.currentTime - reported) < 1) return
    reported = video.currentTime
    report('progress', video)
  })
  observe('pause', video => {
    if (!video.ended) report('paused', video)
  })
  observe('ended', video => {
    if (video.ended) report('ended', video)
  })

  addEventListener('message', event => {
    const data = event.data
    if (!event.isTrusted || event.origin !== appOrigin || event.source !== parent || data?.type !== prefix + 'seek' ||
      !Number.isFinite(data.time) || data.time < 0) return
    const video = document.querySelector(videoSelector)
    if (video instanceof HTMLVideoElement) video.currentTime = data.time
  })
}
