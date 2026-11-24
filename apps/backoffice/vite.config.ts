import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { fileURLToPath, URL } from 'node:url'

// The back office is served under /admin/ by the same nginx that serves the game,
// so it shares the game's address and port, and the API is same-origin: no CORS,
// no second port to keep free on a shared server.
//
// In development Vite plays nginx's part: it serves the page under /admin/ and
// proxies /v1 to the API, which is why the app never needs an API address of its own.
const api = process.env.API_PROXY ?? 'http://localhost:8090'

export default defineConfig({
  base: '/admin/',
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    host: true,
    port: 5175,
    strictPort: true,
    proxy: { '/v1': { target: api, changeOrigin: false } },
  },
  preview: {
    port: 5175,
    strictPort: true,
    proxy: { '/v1': { target: api, changeOrigin: false } },
  },
})
