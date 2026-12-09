import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import { workerScripts } from './streaming/files.mjs'

function streamingPath(name) {
  return fileURLToPath(new URL('./streaming/' + name, import.meta.url))
}
const paths = workerScripts.map(streamingPath)
const license = 'vendor/megajs-LICENSE.txt'
const appLicense = fileURLToPath(new URL('../LICENSE', import.meta.url))
function worker() {
  // Avoid nested synchronous script fetches during the first WebView2 worker installation.
  return paths.map(path => readFileSync(path, 'utf8')).join('\n;\n')
}

export default defineConfig({
  plugins: [{
    name: 'streaming-assets',
    apply: 'build',
    buildStart() {
      for (const path of [...paths, streamingPath(license)]) this.addWatchFile(path)
      this.emitFile({ type: 'asset', fileName: 'sw.js', source: worker() })
      this.emitFile({ type: 'asset', fileName: license, source: readFileSync(streamingPath(license)) })
    },
  }, {
    name: 'app-license',
    apply: 'build',
    buildStart() {
      this.addWatchFile(appLicense)
      this.emitFile({ type: 'asset', fileName: 'LICENSE.txt', source: readFileSync(appLicense) })
    },
  }, {
    name: 'serve-streaming-assets',
    apply: 'serve',
    configureServer(server) {
      server.middlewares.use((request, response, next) => {
        if (request.url === '/sw.js') {
          response.setHeader('Content-Type', 'text/javascript')
          response.end(worker())
        } else if (request.url === '/' + license) {
          response.setHeader('Content-Type', 'text/plain')
          response.end(readFileSync(streamingPath(license)))
        } else next()
      })
    },
  }],
})
