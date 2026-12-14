import { defineConfig, externalizeDepsPlugin } from 'electron-vite'
import react from '@vitejs/plugin-react'
import { resolve } from 'path'
import { readFileSync } from 'fs'
import { readAppMeta } from './src/main/appMeta'
import { readUpdateConfig } from './src/main/updateConfig'

// Metadados do produto para o "Sobre" do app (021/C-2104, C-2105), lidos do package.json do desktop no build.
// A versão não entra aqui: o main usa app.getVersion() em tempo de execução.
const desktopPkg = JSON.parse(readFileSync(resolve(__dirname, 'package.json'), 'utf-8'))
const appMeta = readAppMeta(desktopPkg)
// Atualização automática (060/C-6007): chave mlab.autoUpdate e repositório do build.publish.
const updateConfig = readUpdateConfig(desktopPkg)

export default defineConfig({
  main: {
    plugins: [externalizeDepsPlugin()],
    define: {
      __MLAB_APP_META__: JSON.stringify(appMeta),
      __MLAB_UPDATE_CONFIG__: JSON.stringify(updateConfig)
    },
    build: {
      rollupOptions: {
        input: resolve(__dirname, 'src/main/main.ts')
      }
    }
  },
  preload: {
    plugins: [externalizeDepsPlugin()],
    build: {
      rollupOptions: {
        input: resolve(__dirname, 'src/main/preload.ts')
      }
    }
  },
  renderer: {
    root: resolve(__dirname, 'src/renderer'),
    server: {
      port: 5174
    },
    plugins: [react()],
    resolve: {
      alias: {
        '@renderer': resolve(__dirname, 'src/renderer'),
        '@mlab/types': resolve(__dirname, '../../packages/types/src/index.ts')
      }
    },
    build: {
      rollupOptions: {
        input: resolve(__dirname, 'src/renderer/index.html')
      }
    }
  }
})
