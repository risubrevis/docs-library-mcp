import { fileURLToPath } from 'node:url'

import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:8765',
      '/mcp': 'http://127.0.0.1:8765',
    },
  },
  build: {
    outDir: 'dist',
    // Keep the tracked .gitkeep anchor (and any prior artifacts) instead of
    // wiping the directory the Go binary embeds.
    emptyOutDir: false,
  },
  test: {
    environment: 'jsdom',
  },
})
