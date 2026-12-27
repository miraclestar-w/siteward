import { defineConfig, type Plugin } from 'vite'
import type { IncomingMessage, ServerResponse } from 'node:http'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

function rejectInvalidURL(request: IncomingMessage, response: ServerResponse, next: () => void) {
  try { decodeURIComponent(request.url ?? '/') }
  catch {
    response.statusCode = 400
    response.setHeader('Content-Type', 'text/html; charset=utf-8')
    response.end('<!doctype html><html lang="zh-CN"><meta charset="utf-8"><p>链接格式无效，请返回总览或重新扫描。</p><a href="/">返回总览</a></html>')
    return
  }
  next()
}

const invalidURLGuard: Plugin = {
  name: 'siteward-invalid-url',
  configureServer(server) { server.middlewares.use(rejectInvalidURL) },
  configurePreviewServer(server) { server.middlewares.use(rejectInvalidURL) },
}

const apiTarget = process.env.VITE_API_TARGET || 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [invalidURLGuard, react(), tailwindcss()],
  build: {
    manifest: 'precache-manifest.json',
    chunkSizeWarningLimit: 600,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules/echarts') || id.includes('node_modules/zrender')) {
            return 'echarts'
          }
          if (id.includes('node_modules/react') || id.includes('node_modules/@tanstack/react-query')) {
            return 'vendor-react'
          }
          if (id.includes('node_modules/lucide-react')) {
            return 'icons'
          }
        },
      },
    },
  },
  preview: {
    proxy: {
      '/api': { target: apiTarget, changeOrigin: true, ws: true },
      '/catalog/assets': { target: apiTarget, changeOrigin: true },
      '/healthz': { target: apiTarget, changeOrigin: true },
      '/readyz': { target: apiTarget, changeOrigin: true },
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: apiTarget,
        changeOrigin: true,
        ws: true,
      },
      '/catalog/assets': {
        target: apiTarget,
        changeOrigin: true,
      },
      '/healthz': {
        target: apiTarget,
        changeOrigin: true,
      },
    },
  },
})
