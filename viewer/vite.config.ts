import { defineConfig } from 'vite'

export default defineConfig({
  server: {
    proxy: {
      '/viewer': {
        target: 'ws://localhost:8080',
        ws: true,
        changeOrigin: true,
      },
    },
  },
})
