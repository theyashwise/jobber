import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    host: '0.0.0.0', // needed so Docker can expose the port
    port: 5173,
    proxy: {
      // Proxy /api requests to the Go backend.
      // In Docker, the backend service is named "app" — set VITE_API_URL to override.
      '/api': {
        target: process.env.VITE_API_URL || 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
})

