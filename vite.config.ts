import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'

// Fake data needs no backend. Once the Go backend exists, set VITE_BACKEND
// (e.g. http://localhost:2718 or https://<camera>/local/cameravms) in .env.local
// and the dev server proxies api/ and ws/ to it.
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const target = env.VITE_BACKEND
  return {
    base: './',
    plugins: [vue()],
    server: {
      port: 5173,
      proxy: target
        ? {
            '/api': { target, changeOrigin: true, secure: false },
            '/ws': { target, changeOrigin: true, secure: false, ws: true },
          }
        : undefined,
    },
  }
})
