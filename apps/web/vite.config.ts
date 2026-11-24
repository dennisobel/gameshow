import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { fileURLToPath, URL } from 'node:url'

// In Docker the page and the API share one address, because nginx proxies /v1 to the API:
// no CORS, and the refresh cookie works. In development Vite can play nginx's part: set
// API_PROXY (for example http://localhost:8090) and /v1, game sockets included, goes to the
// API, so the app is same-origin there too. Without it nothing is proxied.
const api = process.env.API_PROXY

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    host: true,
    proxy: api ? { '/v1': { target: api, ws: true } } : undefined,
  },
})
