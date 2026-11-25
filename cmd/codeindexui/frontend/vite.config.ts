import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const apiPort = env.CODEINDEXUI_API_PORT || '28080'

  return {
    plugins: [react()],
    server: {
      port: 28081,
      proxy: { '/api': `http://127.0.0.1:${apiPort}` },
    },
  }
})
