import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  // Relative asset URLs: the server sets <base href> to wherever the console
  // is mounted, so one build serves /, /guest, /console and /org.
  base: './',
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@plugins': fileURLToPath(new URL('../plugins', import.meta.url)),
    },
    // Plugin sources live outside web/; resolve their imports from here.
    dedupe: ['react', 'react-dom', 'react-router', 'react-i18next', 'i18next', '@tanstack/react-query', 'lucide-react'],
  },
  server: {
    proxy: { '/api': 'http://127.0.0.1:8080' },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    chunkSizeWarningLimit: 900,
  },
})
