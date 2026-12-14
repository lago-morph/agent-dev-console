import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  // Served under <externalPath>/ by adc-console (docs/04 §3.1): relative asset URLs.
  base: './',
  test: {
    environment: 'jsdom',
    environmentOptions: { jsdom: { url: 'http://console.test/' } },
    setupFiles: ['./src/test/setup.ts'],
    // Several agents share the host: keep the worker count small.
    maxWorkers: 2,
  },
})
