import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

const api = process.env.NOTEWISE_API || 'http://127.0.0.1:8765'

export default defineConfig({
  plugins: [vue()],
  // The server's CSP blocks data: URLs, so assets are never inlined.
  build: { assetsInlineLimit: 0 },
  server: {
    host: '127.0.0.1',
    proxy: {
      '/api': {
        target: api,
        changeOrigin: true,
        configure(proxy) {
          // changeOrigin only rewrites Host. The API also checks Origin, so
          // the dev page's own origin is replaced. Other origins are passed
          // on unchanged and stay blocked.
          proxy.on('proxyReq', (proxyReq, req) => {
            if (req.headers.origin === `http://${req.headers.host}`) {
              proxyReq.setHeader('origin', api)
            }
          })
        },
      },
    },
  },
})
