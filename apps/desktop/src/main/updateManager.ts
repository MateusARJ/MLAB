import type { UpdateCheckResult, UpdateMode, UpdateState, UpdateStatus } from '@mlab/types'
import type { UpdatePrefs } from './updatePrefs'

/**
 * Atualização automática do app do professor (060, ADR 0015).
 *
 * Máquina de estados da spec §8 sobre o `electron-updater`, com as dependências injetadas para teste (padrão do
 * `backendManager.ts`). Regras centrais:
 * - nada acontece com sala ativa; um download em andamento é cancelado e retomado ao sair da sala (RF-6004);
 * - verificação automática 2 s depois de toda partida e, ao voltar ao dashboard, no máximo 1 vez por hora
 *   (C-6003 revista);
 * - erros e falta de internet são silenciosos (RF-6003);
 * - a instalação só é lançada pelo encerramento único do app, por `installOnExit` (C-6005).
 */

export const INITIAL_CHECK_DELAY_MS = 2_000
/** Intervalo mínimo entre verificações automáticas na volta ao dashboard; a de partida ignora (C-6003 revista). */
export const AUTO_CHECK_INTERVAL_MS = 60 * 60 * 1000
export const CHECK_TIMEOUT_MS = 30_000

const VERSION_RE = /^\d+\.\d+\.\d+$/

/** Token de cancelamento do `builder-util-runtime` (só o que usamos). */
export interface CancellationTokenLike {
  cancel(): void
}

/** Subconjunto da API do `autoUpdater` do `electron-updater` 6.1.9 usado aqui. */
export interface UpdaterLike {
  autoDownload: boolean
  autoInstallOnAppQuit: boolean
  allowDowngrade: boolean
  allowPrerelease: boolean
  checkForUpdates(): Promise<{ updateInfo?: { version?: unknown }; cancellationToken?: unknown } | null>
  downloadUpdate(cancellationToken?: never): Promise<unknown>
  install(isSilent?: boolean, isForceRunAfter?: boolean): boolean
  on(event: 'download-progress', listener: (info: { percent?: unknown }) => void): unknown
  on(event: 'error', listener: (err: unknown) => void): unknown
}

export interface UpdateManagerDeps {
  mode: UpdateMode
  /** `null` com `mode: 'off'`: o `electron-updater` nem é carregado. */
  updater: UpdaterLike | null
  /** `app.getVersion()`. */
  currentVersion: string
  owner: string
  repo: string
  loadPrefs(): UpdatePrefs
  savePrefs(prefs: UpdatePrefs): void
  createCancellationToken(): CancellationTokenLike
  openExternal(url: string): void
  now(): number
  setTimeout(fn: () => void, ms: number): unknown
  clearTimeout(handle: unknown): void
  log(msg: string): void
  onState(state: UpdateState): void
}

/** Modo de atualização desta instalação (060/C-6006). */
export function resolveUpdateMode(input: {
  autoUpdate: boolean
  isPackaged: boolean
  platform: NodeJS.Platform
  appImage?: string
}): UpdateMode {
  if (!input.autoUpdate || !input.isPackaged) return 'off'
  if (input.platform === 'win32') return 'auto'
  if (input.platform === 'linux') return input.appImage ? 'auto' : 'notify'
  if (input.platform === 'darwin') return 'notify'
  return 'off'
}

/** Página da release no GitHub; versão fora de `MAJOR.MINOR.PATCH` cai na release mais recente (060/C-6008). */
export function releasePageUrl(owner: string, repo: string, version: string | undefined): string {
  const base = `https://github.com/${encodeURIComponent(owner)}/${encodeURIComponent(repo)}/releases`
  return version && VERSION_RE.test(version) ? `${base}/tag/v${version}` : `${base}/latest`
}

/** `true` se `candidate` (`MAJOR.MINOR.PATCH`) for maior que `current` (060/RN-6001). */
export function isNewerVersion(candidate: unknown, current: string): candidate is string {
  if (typeof candidate !== 'string' || !VERSION_RE.test(candidate)) return false
  const a = candidate.split('.').map(Number)
  const b = current.split(/[.+-]/).slice(0, 3).map(Number)
  for (let i = 0; i < 3; i++) {
    const x = a[i]
    const y = Number.isFinite(b[i]) ? b[i] : 0
    if (x !== y) return x > y
  }
  return false
}

class CheckTimeoutError extends Error {
  constructor() {
    super(`verificação excedeu ${CHECK_TIMEOUT_MS} ms`)
  }
}

export class UpdateManager {
  private status: UpdateStatus = 'idle'
  private version: string | undefined
  private percent: number | undefined
  private roomActive = false
  private lastManualResult: UpdateCheckResult | undefined
  private prefs: UpdatePrefs
  private startTimer: unknown = null
  private checkGen = 0
  private currentCheck: Promise<UpdateCheckResult> | null = null
  private downloadGen = 0
  private downloadToken: CancellationTokenLike | null = null
  private resumeDownload = false
  private installRequested = false

  constructor(private readonly deps: UpdateManagerDeps) {
    this.prefs = deps.loadPrefs()
    const updater = deps.updater
    if (deps.mode === 'off' || !updater) return
    // Download e instalação comandados por este manager; nunca downgrade nem prerelease (C-6005, RN-6001, RF-6001).
    updater.autoDownload = false
    updater.autoInstallOnAppQuit = false
    updater.allowDowngrade = false
    updater.allowPrerelease = false
    updater.on('download-progress', (info) => this.onProgress(info?.percent))
    // Sem ouvinte de 'error' o EventEmitter lançaria; o tratamento real fica em cada promessa.
    updater.on('error', (err) => this.deps.log(`[Update] Erro do updater: ${errorText(err)}`))
  }

  /** Agenda a verificação de partida, que ignora o intervalo mínimo (RF-6002, C-6003 revista). */
  start(): void {
    this.deps.log(`[Update] Modo: ${this.deps.mode}; verificação automática ${this.prefs.autoCheck ? 'ligada' : 'desligada'}`)
    if (!this.active) return
    this.startTimer = this.deps.setTimeout(() => {
      this.startTimer = null
      this.maybeAutoCheck({ ignoreInterval: true })
    }, INITIAL_CHECK_DELAY_MS)
  }

  getState(): UpdateState {
    const status: UpdateStatus = this.active ? this.status : 'idle'
    const state: UpdateState = {
      mode: this.deps.mode,
      status,
      autoCheck: this.prefs.autoCheck,
      roomActive: this.roomActive
    }
    if (this.version && (status === 'downloading' || status === 'ready' || status === 'available')) {
      state.version = this.version
    }
    if (status === 'downloading') state.percent = this.percent ?? 0
    if (this.lastManualResult) state.lastManualResult = this.lastManualResult
    return state
  }

  /** Sala ativa: interrompe tudo; fim da sala: retoma o download ou verifica se o intervalo venceu (RF-6004). */
  setRoomActive(active: boolean): void {
    if (active === this.roomActive) return
    this.roomActive = active
    if (!this.active) {
      this.emit()
      return
    }
    if (active) {
      if (this.startTimer !== null) {
        this.deps.clearTimeout(this.startTimer)
        this.startTimer = null
      }
      if (this.status === 'checking') {
        this.checkGen++
        this.currentCheck = null
        this.status = 'idle'
        this.deps.log('[Update] Verificação descartada: sala ativa')
      } else if (this.status === 'downloading') {
        this.downloadGen++
        this.downloadToken?.cancel()
        this.downloadToken = null
        this.resumeDownload = true
        this.status = 'idle'
        this.percent = undefined
        this.deps.log(`[Update] Download da ${this.version} cancelado: sala ativa`)
      }
      this.emit()
      return
    }
    this.emit()
    if (this.resumeDownload && this.version && this.status === 'idle') {
      this.deps.log(`[Update] Retomando o download da ${this.version}`)
      this.startDownload()
      return
    }
    this.maybeAutoCheck()
  }

  /** "Verificar agora" (RF-6010): ignora intervalo e preferência; nunca com sala ativa ou modo `off`. */
  async checkNow(): Promise<UpdateCheckResult> {
    if (!this.active || this.roomActive) return 'failed'
    let result: UpdateCheckResult
    if (this.status === 'checking' && this.currentCheck) {
      result = await this.currentCheck
    } else if (this.status === 'downloading' || this.status === 'ready' || this.status === 'available') {
      result = 'available'
    } else {
      result = await this.runCheck('manual')
    }
    this.lastManualResult = result
    this.emit()
    return result
  }

  /** Liga/desliga a verificação automática e persiste (RF-6009). */
  setAutoCheck(enabled: unknown): UpdateState {
    if (typeof enabled !== 'boolean') return this.getState()
    if (enabled !== this.prefs.autoCheck) {
      this.prefs = { ...this.prefs, autoCheck: enabled }
      this.deps.savePrefs(this.prefs)
      this.deps.log(`[Update] Verificação automática ${enabled ? 'ligada' : 'desligada'}`)
      this.emit()
      if (enabled) this.maybeAutoCheck()
    }
    return this.getState()
  }

  /** "Reiniciar e atualizar" só com a atualização baixada e sem sala (C-6005). */
  canInstall(): boolean {
    return this.deps.mode === 'auto' && this.status === 'ready' && !this.roomActive
  }

  /**
   * Lança o instalador. Chamado pelo `shutdown()` do main, depois de sala, overlay e backend encerrados e logo antes
   * de `app.exit(0)` (C-6005). Síncrono e de uma vez só.
   */
  installOnExit(opts: { runAfter: boolean }): boolean {
    const updater = this.deps.updater
    if (this.installRequested || this.deps.mode !== 'auto' || this.status !== 'ready' || !updater) return false
    this.installRequested = true
    try {
      const ok = updater.install(true, opts.runAfter)
      this.deps.log(`[Update] Instalação da ${this.version} ${ok ? 'iniciada' : 'recusada'} (reabrir: ${opts.runAfter})`)
      return ok
    } catch (err) {
      this.deps.log(`[Update] Falha ao iniciar a instalação: ${errorText(err)}`)
      return false
    }
  }

  /** "Baixar" no macOS e no .deb: abre a página da release, com URL montada aqui (RF-6008). */
  openDownload(): boolean {
    if (this.deps.mode !== 'notify' || this.status !== 'available') return false
    const url = releasePageUrl(this.deps.owner, this.deps.repo, this.version)
    this.deps.log(`[Update] Abrindo ${url}`)
    this.deps.openExternal(url)
    return true
  }

  private get active(): boolean {
    return this.deps.mode !== 'off' && this.deps.updater !== null
  }

  private maybeAutoCheck(opts: { ignoreInterval?: boolean } = {}): void {
    if (!this.active || this.roomActive || !this.prefs.autoCheck || this.status !== 'idle') return
    const last = this.prefs.lastAutoCheckAt
    if (!opts.ignoreInterval && last !== null && this.deps.now() - last < AUTO_CHECK_INTERVAL_MS) return
    void this.runCheck('auto')
  }

  private runCheck(kind: 'auto' | 'manual'): Promise<UpdateCheckResult> {
    const gen = ++this.checkGen
    this.status = 'checking'
    this.emit()
    this.deps.log(`[Update] Verificando (${kind === 'auto' ? 'automática' : 'manual'})`)
    const check = this.doCheck(kind, gen).finally(() => {
      if (this.currentCheck === check) this.currentCheck = null
    })
    this.currentCheck = check
    return check
  }

  private async doCheck(kind: 'auto' | 'manual', gen: number): Promise<UpdateCheckResult> {
    const updater = this.deps.updater as UpdaterLike
    let timer: unknown = null
    try {
      const result = await Promise.race([
        updater.checkForUpdates(),
        new Promise<never>((_, reject) => {
          timer = this.deps.setTimeout(() => reject(new CheckTimeoutError()), CHECK_TIMEOUT_MS)
        })
      ])
      if (gen !== this.checkGen) return 'failed'
      if (kind === 'auto') {
        this.prefs = { ...this.prefs, lastAutoCheckAt: this.deps.now() }
        this.deps.savePrefs(this.prefs)
      }
      const version = result?.updateInfo?.version
      if (result?.cancellationToken && isNewerVersion(version, this.deps.currentVersion)) {
        this.version = version
        this.deps.log(`[Update] Versão ${version} disponível`)
        if (this.deps.mode === 'auto') {
          this.startDownload()
        } else {
          this.status = 'available'
          this.emit()
        }
        return 'available'
      }
      this.deps.log(`[Update] Nenhuma versão nova (instalada ${this.deps.currentVersion})`)
      this.status = 'idle'
      this.emit()
      return 'latest'
    } catch (err) {
      this.deps.log(`[Update] Verificação falhou: ${errorText(err)}`)
      if (gen === this.checkGen) {
        this.status = 'idle'
        this.emit()
      }
      return 'failed'
    } finally {
      if (timer !== null) this.deps.clearTimeout(timer)
    }
  }

  private startDownload(): void {
    const updater = this.deps.updater as UpdaterLike
    const gen = ++this.downloadGen
    const token = this.deps.createCancellationToken()
    this.downloadToken = token
    this.resumeDownload = false
    this.status = 'downloading'
    this.percent = 0
    this.emit()
    this.deps.log(`[Update] Baixando a ${this.version}`)
    updater
      .downloadUpdate(token as never)
      .then(() => {
        if (gen !== this.downloadGen) return
        this.downloadToken = null
        this.status = 'ready'
        this.percent = undefined
        this.deps.log(`[Update] ${this.version} baixada e pronta para instalar`)
        this.emit()
      })
      .catch((err: unknown) => {
        if (gen !== this.downloadGen) return
        this.downloadToken = null
        this.deps.log(`[Update] Download falhou: ${errorText(err)}`)
        this.status = 'idle'
        this.percent = undefined
        this.version = undefined
        this.emit()
      })
  }

  private onProgress(raw: unknown): void {
    if (this.status !== 'downloading' || typeof raw !== 'number' || !Number.isFinite(raw)) return
    const percent = Math.max(0, Math.min(100, Math.floor(raw)))
    if (percent === this.percent) return
    const previous = this.percent ?? 0
    this.percent = percent
    if (Math.floor(percent / 25) > Math.floor(previous / 25)) this.deps.log(`[Update] Download em ${percent}%`)
    this.emit()
  }

  private emit(): void {
    try {
      this.deps.onState(this.getState())
    } catch (err) {
      this.deps.log(`[Update] Falha ao enviar o estado: ${errorText(err)}`)
    }
  }
}

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}
