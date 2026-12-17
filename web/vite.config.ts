import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// During development misiv-admin runs on its own (go run ./cmd/misiv-admin)
// and Vite sends /api there. In a build, misiv-admin serves dist/ itself.
export default defineConfig({
  plugins: [vue(), tailwindcss()],
  // Relative paths: the page can be in a folder of a web server.
  base: './',
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 5204,
    proxy: { '/api': 'http://127.0.0.1:8094' },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
