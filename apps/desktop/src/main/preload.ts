import { contextBridge, ipcRenderer } from 'electron'
import type {
  AnnotationSessionState,
  AnnotationShortcutCommand,
  AnnotationToolbarRect,
  AppInfo,
  CaptureSource,
  CaptureSourceType,
  CursorState,
  RecordingFormat,
  UpdateCheckResult,
  UpdateMode,
  UpdateState,
  UpdateStatus
} from '@mlab/types'

/** Estado do backend embarcado (053, contrato ipc-backend-status.md). Igual ao BackendStatus do main. */
export type BackendStatus = 'down' | 'restarting' | 'up' | 'failed'
const BACKEND_STATUSES: readonly BackendStatus[] = ['down', 'restarting', 'up', 'failed']

/** Valores aceitos no evento `update:state` (060, contrato ipc-update.md). */
const UPDATE_MODES: readonly UpdateMode[] = ['auto', 'notify', 'off']
const UPDATE_STATUSES: readonly UpdateStatus[] = ['idle', 'checking', 'downloading', 'ready', 'available']

/**
 * Preload script — expõe APIs do Electron ao renderer de forma segura.
 *
 * REGRA: o renderer NUNCA acessa APIs do Node.js diretamente.
 * Toda comunicação com o main process ocorre exclusivamente via este bridge.
 */

export type ScreenSource = CaptureSource

export interface SaveRecordingResult {
  success: boolean
  cancelled?: boolean
  filePath?: string
  error?: string
}

export interface ElectronAPI {
  /**
   * Retorna a lista de telas e/ou janelas disponíveis para captura.
   * Internamente usa desktopCapturer.getSources() no main process.
   */
  getScreenSources: (type?: CaptureSourceType) => Promise<CaptureSource[]>

  /**
   * Salva a gravação local de vídeo da aula via diálogo nativo do SO.
   */
  saveRecordedVideo: (
    buffer: ArrayBuffer,
    defaultName?: string,
    format?: RecordingFormat
  ) => Promise<SaveRecordingResult>

  /**
   * Copia texto para a área de transferência do SO de forma nativa.
   */
  copyToClipboard: (text: string) => Promise<boolean>

  /**
   * Retorna a chave de host desta execução, usada somente no header X-MLab-Host-Key
   * de POST /auth/session ao backend local (ADR 0006).
   */
  getHostKey: () => Promise<string>

  /**
   * Retorna nome, versão, descrição e copyright do MLab para o rodapé e o diálogo "Sobre" (021).
   */
  getAppInfo: () => Promise<AppInfo>

  /**
   * Registra ou desregistra a sala ativa atual no processo principal para encerramento automático ao fechar a janela.
   */
  setActiveRoom: (room: { id: string; token?: string } | null) => Promise<void>

  /**
   * Altera dinamicamente a proteção de conteúdo da janela (oculta o MLab na captura ao vivo).
   */
  setContentProtection: (enabled: boolean) => Promise<boolean>

  /**
   * Captura a janela do MLab e copia a imagem diretamente para a área de transferência do SO.
   */
  captureWindowToClipboard: () => Promise<boolean>

  /**
   * Inicia o rastreamento de presença e posição do cursor para ocultação contextual na transmissão.
   * Suporta também modo de múltiplas janelas via `allowedSourceIds`.
   */
  startCursorTracking: (target: {
    sourceId: string
    type: CaptureSourceType
    displayId?: string
    allowedSourceIds?: string[]
    /** Janela fixada (032): alvo do cursor preso a ela; só vale se estiver em `allowedSourceIds`. */
    pinnedSourceId?: string
  }) => Promise<boolean>

  /**
   * Encerra o rastreamento de presença do cursor e de múltiplas janelas.
   */
  stopCursorTracking: () => Promise<void>

  /**
   * Inscreve um callback para ser notificado quando a janela ativa mudar entre as janelas autorizadas pelo professor.
   */
  onActiveWindowChanged: (cb: (data: { sourceId: string }) => void) => () => void

  /**
   * Inscreve um callback para ser notificado quando uma janela não autorizada estiver em primeiro plano.
   */
  onActiveWindowUnauthorized: (cb: (data: { isUnauthorized: boolean }) => void) => () => void

  /**
   * Inscreve um callback para o estado do backend embarcado: down, restarting, up, failed (053/RF-5304,
   * contrato ipc-backend-status.md). Devolve a função de remoção.
   */
  onBackendStatus: (cb: (status: BackendStatus) => void) => () => void

  /**
   * Inscreve um callback para receber atualizações de visibilidade e posição do cursor.
   */
  onCursorState: (cb: (state: CursorState) => void) => () => void

  /**
   * Inicia a janela de overlay transparente externa de marcação e lupa.
   * Em tela cheia, a janela é capturada pelo sistema (sem proteção de conteúdo): marcações, Lupa e a barra
   * flutuante aparecem para os alunos. Em janela específica, a janela do overlay não é capturada: o worker de
   * vídeo desenha marcações e Lupa no quadro e a barra não aparece.
   */
  startAnnotationOverlay: () => Promise<boolean>

  /**
   * Encerra a janela de overlay transparente externa de marcação e lupa.
   */
  stopAnnotationOverlay: () => Promise<void>

  /**
   * Sincroniza o estado das marcações e da lupa entre a janela do MLab e o overlay externo.
   */
  syncAnnotationState: (state: AnnotationSessionState) => Promise<void>

  /**
   * Controla se os cliques de mouse devem atravessar o overlay externo (click-through) ou ser capturados para desenho/barra.
   */
  setAnnotationOverlayIgnoreMouse: (ignore: boolean) => Promise<void>

  /**
   * Informa ao main o retângulo da barra de marcação no overlay (ou null quando não deve capturar o mouse).
   * No Linux o main usa esse retângulo para tirar o overlay do click-through sob o ponteiro (009, RF-901/RF-902).
   */
  setAnnotationToolbarRect: (rect: AnnotationToolbarRect | null) => Promise<void>

  /**
   * Inscreve um callback para receber atualizações de estado da sessão de marcação e lupa.
   */
  onAnnotationStateSync: (cb: (state: AnnotationSessionState) => void) => () => void

  /**
   * Inscreve um callback para receber comandos de atalhos globais do SO (Alt+Shift+...).
   */
  onAnnotationShortcutCommand: (cb: (command: AnnotationShortcutCommand) => void) => () => void

  /**
   * Informa ao main a quantidade de mãos levantadas da sala (só o número), para a barra de marcação (017, RF-179).
   */
  setAnnotationRaisedHands: (count: number) => Promise<void>

  /**
   * Inscreve o overlay para receber a quantidade de mãos levantadas (017, RF-171).
   */
  onAnnotationRaisedHands: (cb: (count: number) => void) => () => void

  /** Estado atual da atualização automática (060, `update:get-state`). */
  getUpdateState: () => Promise<UpdateState>

  /** "Verificar agora" (060/RF-6010, `update:check-now`). */
  checkForUpdatesNow: () => Promise<UpdateCheckResult>

  /** "Reiniciar e atualizar": só com a atualização pronta e sem sala (060/RF-6006, `update:install-now`). */
  installUpdateNow: () => Promise<boolean>

  /** "Baixar" no macOS e no .deb: abre a página da release (060/RF-6008, `update:open-download`). */
  openUpdateDownload: () => Promise<boolean>

  /** Liga/desliga a verificação automática (060/RF-6009, `update:set-auto-check`). */
  setUpdateAutoCheck: (enabled: boolean) => Promise<UpdateState>

  /** Inscreve um callback para as mudanças de estado da atualização (060, `update:state`). Devolve a remoção. */
  onUpdateState: (cb: (state: UpdateState) => void) => () => void
}

const api: ElectronAPI = {
  getScreenSources: (type) => ipcRenderer.invoke('get-screen-sources', type),
  saveRecordedVideo: (buffer, defaultName, format) =>
    ipcRenderer.invoke('save-recorded-video', { buffer, defaultName, format }),
  getHostKey: () => ipcRenderer.invoke('get-host-key'),
  getAppInfo: () => ipcRenderer.invoke('get-app-info'),
  // A escrita é feita no processo principal: `clipboard` não existe em preload com sandbox (002/S7).
  copyToClipboard: (text: string) => ipcRenderer.invoke('write-clipboard-text', text),
  setActiveRoom: (room) => ipcRenderer.invoke('set-active-room', room),
  setContentProtection: (enabled: boolean) => ipcRenderer.invoke('set-content-protection', enabled),
  captureWindowToClipboard: () => ipcRenderer.invoke('capture-window-to-clipboard'),
  startCursorTracking: (target) => ipcRenderer.invoke('cursor-tracking:start', target),
  stopCursorTracking: () => ipcRenderer.invoke('cursor-tracking:stop'),
  onCursorState: (cb) => {
    const listener = (_event: unknown, state: CursorState) => {
      if (state && typeof cb === 'function') {
        cb(state)
      }
    }
    ipcRenderer.on('cursor-state', listener)
    return () => {
      ipcRenderer.removeListener('cursor-state', listener)
    }
  },
  startAnnotationOverlay: () => ipcRenderer.invoke('annotation-overlay:start'),
  stopAnnotationOverlay: () => ipcRenderer.invoke('annotation-overlay:stop'),
  syncAnnotationState: (state) => ipcRenderer.invoke('annotation-overlay:sync-state', state),
  setAnnotationOverlayIgnoreMouse: (ignore) =>
    ipcRenderer.invoke('annotation-overlay:set-ignore-mouse', ignore),
  setAnnotationToolbarRect: (rect) => ipcRenderer.invoke('annotation-overlay:toolbar-rect', rect),
  onAnnotationStateSync: (cb) => {
    const listener = (_event: unknown, state: AnnotationSessionState) => {
      if (state && typeof cb === 'function') {
        cb(state)
      }
    }
    ipcRenderer.on('annotation-overlay:state', listener)
    return () => {
      ipcRenderer.removeListener('annotation-overlay:state', listener)
    }
  },
  onAnnotationShortcutCommand: (cb) => {
    const listener = (_event: unknown, command: AnnotationShortcutCommand) => {
      if (command && typeof cb === 'function') {
        cb(command)
      }
    }
    ipcRenderer.on('annotation-overlay:shortcut', listener)
    return () => {
      ipcRenderer.removeListener('annotation-overlay:shortcut', listener)
    }
  },
  setAnnotationRaisedHands: (count) => ipcRenderer.invoke('annotation-overlay:raised-hands', count),
  onAnnotationRaisedHands: (cb) => {
    const listener = (_event: unknown, count: unknown) => {
      if (typeof count === 'number' && typeof cb === 'function') {
        cb(count)
      }
    }
    ipcRenderer.on('annotation-overlay:raised-hands', listener)
    return () => {
      ipcRenderer.removeListener('annotation-overlay:raised-hands', listener)
    }
  },
  onActiveWindowChanged: (cb) => {
    const listener = (_event: unknown, data: { sourceId: string }) => {
      if (data && typeof cb === 'function') {
        cb(data)
      }
    }
    ipcRenderer.on('active-window-changed', listener)
    return () => {
      ipcRenderer.removeListener('active-window-changed', listener)
    }
  },
  onActiveWindowUnauthorized: (cb) => {
    const listener = (_event: unknown, data: { isUnauthorized: boolean }) => {
      if (data && typeof cb === 'function') {
        cb(data)
      }
    }
    ipcRenderer.on('active-window-unauthorized', listener)
    return () => {
      ipcRenderer.removeListener('active-window-unauthorized', listener)
    }
  },
  onBackendStatus: (cb) => {
    const listener = (_event: unknown, status: BackendStatus) => {
      if (BACKEND_STATUSES.includes(status) && typeof cb === 'function') {
        cb(status)
      }
    }
    ipcRenderer.on('backend:status', listener)
    return () => {
      ipcRenderer.removeListener('backend:status', listener)
    }
  },
  getUpdateState: () => ipcRenderer.invoke('update:get-state'),
  checkForUpdatesNow: () => ipcRenderer.invoke('update:check-now'),
  installUpdateNow: () => ipcRenderer.invoke('update:install-now'),
  openUpdateDownload: () => ipcRenderer.invoke('update:open-download'),
  setUpdateAutoCheck: (enabled) => ipcRenderer.invoke('update:set-auto-check', enabled),
  onUpdateState: (cb) => {
    const listener = (_event: unknown, state: UpdateState) => {
      if (
        state &&
        UPDATE_MODES.includes(state.mode) &&
        UPDATE_STATUSES.includes(state.status) &&
        typeof cb === 'function'
      ) {
        cb(state)
      }
    }
    ipcRenderer.on('update:state', listener)
    return () => {
      ipcRenderer.removeListener('update:state', listener)
    }
  }
}

contextBridge.exposeInMainWorld('electronAPI', api)

// Tipo global disponível no renderer
declare global {
  interface Window {
    electronAPI: ElectronAPI
  }
}
