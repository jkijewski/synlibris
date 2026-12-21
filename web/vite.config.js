import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { svelteTesting } from '@testing-library/svelte/vite'
import { writeFileSync } from 'node:fs'

// The build goes into the Go binary (backend/internal/web/dist, go:embed).
// Relative base: DSM serves the UI under /synlibris/.
export default defineConfig({
  base: './',
  plugins: [
    svelte(),
    // component tests only (npm test): browser module resolution and clean-up
    process.env.VITEST ? svelteTesting() : null,
    { name: 'keep-gitkeep', closeBundle() { writeFileSync('../backend/internal/web/dist/.gitkeep', '') } },
  ],
  build: {
    outDir: '../backend/internal/web/dist',
    emptyOutDir: true,
    assetsInlineLimit: 0, // CSP: no data: scripts or styles
    sourcemap: false,
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.js'],
  },
  server: {
    proxy: { '/api': 'http://127.0.0.1:8789' },
  },
})
