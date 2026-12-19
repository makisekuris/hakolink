import path from 'node:path'
import { fileURLToPath } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

const root = path.dirname(fileURLToPath(import.meta.url))

export default defineConfig({
  root,
  base: './',
  server: {
    fs: {
      allow: [
        root,
        path.resolve(root, '../../assets/Web'),
        path.resolve(root, '../../assets/App/Desktop'),
      ],
    },
  },
  plugins: [vue(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(root, 'src'),
    },
  },
  ssgOptions: {
    formatting: 'minify',
    dirStyle: 'nested',
    // Vite emits ./assets for entry files and /assets for server-rendered images.
    onPageRendered(route, html) {
      const root = route === '/' ? './' : '../'
      return html.replace(/(src|href)="\.?\/assets\//g, `$1="${root}assets/`)
    },
  },
  build: {
    emptyOutDir: true,
  },
  test: {
    environment: 'jsdom',
    css: true,
    include: ['tests/**/*.test.ts'],
    clearMocks: true,
  },
})
