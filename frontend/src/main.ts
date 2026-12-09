import '../styles/base.css'
import '../styles/navigation.css'
import '../styles/posters.css'
import '../styles/directory.css'
import '../styles/detail.css'
import '../styles/episodes.css'
import '../styles/watch.css'
import { mountApp } from './navigation'
import { initializeLocale } from './shared/i18n'
import { prepareLaunch } from './startup/launch'

const launch = prepareLaunch()
const bindLocale = await initializeLocale()
bindLocale(mountApp(launch))
