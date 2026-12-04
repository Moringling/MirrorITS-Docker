import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig(({ mode }) => {
  const api = loadEnv(mode, '.', 'MIRRORITS_').MIRRORITS_API_ORIGIN || 'http://127.0.0.1:8080'
  return {
    plugins: [vue()],
    server: {
      port: 5173,
      strictPort: true,
      proxy: {
        '/api': api,
      },
    },
    preview: {
      port: 4173,
      proxy: {
        '/api': api,
      },
    },
  }
})
