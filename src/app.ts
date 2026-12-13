import { createTosApp } from 'tos-app-core'
import { createTosAppVue } from 'tos-app-core/vue'
import manifest from '../app.json'

export const metadata = { id: manifest.id, version: manifest.version, name: manifest.name }
export const core = createTosApp({
  id: metadata.id,
  version: metadata.version,
  // Local previews have no TOS preference endpoints.
  preferences: import.meta.env.DEV || ['localhost','127.0.0.1','[::1]'].includes(location.hostname) ? { readTheme: async () => null, readLanguage: async () => null } : {},
  files: true,
  api: {
    blockOnAccessFailure: true,
    onAccessFailure: error => { if (error.kind === 'session') location.assign('/tos/') },
    diagnosticPath: path => ['/info', '/files/list', '/files/stat', '/inspect', '/copy'].includes(path) ? path : '/:endpoint',
  },
})
export const tos = createTosAppVue(core)
