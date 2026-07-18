import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Build output lands in web/dist, which the Go binary embeds.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
})
