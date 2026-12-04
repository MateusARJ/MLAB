import { BrowserWindow } from 'electron'

/**
 * Cadastro da credencial do painel de diagnóstico (058/RF-5805, C-5813, ADR 0013 §3). Um atalho, só com a janela
 * principal em foco, pede ao backend um token de uso único com a chave de host e abre o cadastro numa janela
 * própria, apontada para a própria máquina. Nada disso aparece em menu, botão ou texto.
 */

/** Campos do `before-input-event` usados para reconhecer o atalho. */
export interface ShortcutInput {
  type: string
  key: string
  control: boolean
  shift: boolean
  alt: boolean
  meta: boolean
}

/** Ctrl+Shift+Alt+F12, ao pressionar. */
export function isOpsShortcut(input: ShortcutInput): boolean {
  return (
    input.type === 'keyDown' &&
    input.key === 'F12' &&
    input.control &&
    input.shift &&
    input.alt &&
    !input.meta
  )
}

/** Origem do backend local, a única que a janela de cadastro pode abrir. */
export function backendOrigin(port: number): string {
  return `http://127.0.0.1:${port}`
}

/** Endereço da tela de cadastro para o token. */
export function setupUrl(port: number, token: string): string {
  return `${backendOrigin(port)}/${encodeURIComponent(token)}/`
}

/** Diz se a URL está na origem do backend local. */
export function isBackendUrl(target: string, port: number): boolean {
  try {
    return new URL(target).origin === backendOrigin(port)
  } catch {
    return false
  }
}

type FetchLike = (url: string, init: { method: string; headers: Record<string, string> }) => Promise<{
  ok: boolean
  json: () => Promise<unknown>
}>

/** Pede ao backend o token de cadastro com a chave de host. Devolve null se o backend recusar. */
export async function requestSetupToken(
  port: number,
  hostKey: string,
  fetchFn: FetchLike = fetch as unknown as FetchLike
): Promise<string | null> {
  try {
    const res = await fetchFn(`${backendOrigin(port)}/auth/ops-token`, {
      method: 'POST',
      headers: { 'X-MLab-Host-Key': hostKey }
    })
    if (!res.ok) return null
    const body = (await res.json()) as { token?: unknown }
    return typeof body.token === 'string' && body.token ? body.token : null
  } catch {
    return null
  }
}

let setupWindow: BrowserWindow | null = null

/** Abre (ou traz para a frente) a janela de cadastro. Nunca registra o token nem a chave de host. */
export async function openOpsSetup(options: {
  port: number
  hostKey: string
  parent?: BrowserWindow | null
  log: (msg: string) => void
}): Promise<void> {
  if (setupWindow && !setupWindow.isDestroyed()) {
    setupWindow.focus()
    return
  }
  const token = await requestSetupToken(options.port, options.hostKey)
  if (!token) {
    options.log('[ops] não foi possível abrir o cadastro do painel')
    return
  }

  const win = new BrowserWindow({
    title: ' ',
    width: 520,
    height: 700,
    parent: options.parent ?? undefined,
    autoHideMenuBar: true,
    webPreferences: {
      sandbox: true,
      contextIsolation: true,
      nodeIntegration: false
    }
  })
  setupWindow = win
  win.setMenu(null)
  win.on('closed', () => {
    if (setupWindow === win) setupWindow = null
  })
  win.on('page-title-updated', (event) => event.preventDefault())

  // Só a origem do backend local; nada de novas janelas nem navegação para fora.
  win.webContents.setWindowOpenHandler(() => ({ action: 'deny' }))
  win.webContents.on('will-navigate', (event, url) => {
    if (!isBackendUrl(url, options.port)) event.preventDefault()
  })
  win.webContents.on('will-redirect', (event, url) => {
    if (!isBackendUrl(url, options.port)) event.preventDefault()
  })

  options.log('[ops] janela de cadastro do painel aberta')
  await win.loadURL(setupUrl(options.port, token))
}
