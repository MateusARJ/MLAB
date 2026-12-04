import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import { resolve } from 'path'

// Bundle do painel de diagnóstico (058/RF-5811): entrada própria (ops.html), saída fora de dist/ para o SPA do
// aluno nunca servir nem conter o painel. Caminhos relativos: o painel roda sob um caminho aleatório.
export default defineConfig({
  plugins: [react()],
  base: './',
  publicDir: false,
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
      '@mlab/types': resolve(__dirname, '../../packages/types/src/index.ts')
    }
  },
  build: {
    outDir: 'dist-ops',
    emptyOutDir: true,
    sourcemap: false,
    rollupOptions: {
      input: resolve(__dirname, 'ops.html')
    }
  }
})
