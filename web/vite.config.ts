import { fileURLToPath } from 'node:url'

import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { VitePWA } from 'vite-plugin-pwa'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [
    vue(),
    tailwindcss(),
    VitePWA({
      registerType: 'autoUpdate',
      includeAssets: ['favicon-16.png', 'favicon-32.png', 'apple-touch-icon.png', 'icon.svg'],
      manifest: {
        name: 'docs-library-mcp',
        short_name: 'docs-mcp',
        description: 'Offline local documentation server with MCP and search',
        theme_color: '#4f46e5',
        background_color: '#0f172a',
        display: 'standalone',
        scope: '/',
        start_url: '/',
        icons: [
          { src: 'pwa-192x192.png', sizes: '192x192', type: 'image/png' },
          { src: 'pwa-512x512.png', sizes: '512x512', type: 'image/png' },
          { src: 'icon.svg', sizes: 'any', type: 'image/svg+xml', purpose: 'any' },
        ],
      },
      workbox: {
        globPatterns: ['**/*.{js,css,html,svg,png,ico,woff2}'],
      },
    }),
  ],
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
