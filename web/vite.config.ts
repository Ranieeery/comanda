import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'

import react from '@vitejs/plugin-react'
import { defineConfig, type Plugin } from 'vite'

const hash = (text: string) => createHash('sha256').update(text).digest('hex').slice(0, 16)

/** Writes the service worker with the files of this build. */
const serviceWorker: Plugin = {
  name: 'service-worker',
  apply: 'build',
  enforce: 'post',
  generateBundle: {
    order: 'post',
    handler(_, bundle) {
      const built = Object.keys(bundle).filter((name) => /\.(js|css)$/.test(name) || /latin-wght.*\.woff2$/.test(name))
      const files = ['/', '/manifest.webmanifest', '/icon.svg', '/icon-192.png', ...built.sort().map((name) => `/${name}`)]
      const page = bundle['index.html']
      const source = readFileSync('src/sw.js', 'utf8')
      const version = hash(files.join() + source + readFileSync('public/manifest.webmanifest', 'utf8') + (page?.type === 'asset' ? String(page.source) : ''))
      this.emitFile({ type: 'asset', fileName: 'sw.js', source: `const version = '${version}'\nconst files = ${JSON.stringify(files)}\n${source}` })
    },
  },
}

export default defineConfig({
  plugins: [react(), serviceWorker],
  // Data saved in the device by a version with other fields is not used.
  define: { __API__: JSON.stringify(hash(readFileSync('src/api/schema.d.ts', 'utf8'))) },
  // The Content Security Policy only allows files from the same origin, so nothing is inlined.
  build: { assetsInlineLimit: 0 },
  server: { proxy: { '/api': 'http://localhost:8090' } },
})
