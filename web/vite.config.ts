import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  // The Content Security Policy only allows files from the same origin, so nothing is inlined.
  build: { assetsInlineLimit: 0 },
  server: { proxy: { '/api': 'http://localhost:8090' } },
})
