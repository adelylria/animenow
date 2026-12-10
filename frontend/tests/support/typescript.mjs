// Lets tests import the app's modules the way the bundler resolves them:
// relative imports without the .ts extension, and style sheets, which tests
// do not need. Import this before dynamically importing a module.
import { registerHooks } from 'node:module'

registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier.endsWith('.css')) return { url: 'data:text/javascript,', shortCircuit: true }
    const relative = /^\.{1,2}\//.test(specifier) && !/\.[cm]?[jt]s$/.test(specifier)
    return nextResolve(relative && context.parentURL?.endsWith('.ts') ? specifier + '.ts' : specifier, context)
  },
})
