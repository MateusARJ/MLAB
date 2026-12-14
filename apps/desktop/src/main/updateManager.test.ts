import { describe, it, expect, vi } from 'vitest'
import type { UpdateState } from '@mlab/types'
import {
  UpdateManager,
  resolveUpdateMode,
  releasePageUrl,
  isNewerVersion,
  INITIAL_CHECK_DELAY_MS,
  AUTO_CHECK_INTERVAL_MS,
  CHECK_TIMEOUT_MS,
  type UpdaterLike,
  type UpdateManagerDeps
} from './updateManager'
import type { UpdatePrefs } from './updatePrefs'

function deferred<T>() {
  let resolve!: (v: T) => void
  let reject!: (e: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

const flush = () => new Promise((r) => setImmediate(r))

type CheckResult = Awaited<ReturnType<UpdaterLike['checkForUpdates']>>

function createHarness(opts: { mode?: UpdateManagerDeps['mode']; prefs?: Partial<UpdatePrefs>; now?: number } = {}) {
  const listeners: Record<string, (arg: never) => void> = {}
  const checks: ReturnType<typeof deferred<CheckResult>>[] = []
  const downloads: ReturnType<typeof deferred<unknown>>[] = []
  const tokens: { cancel: ReturnType<typeof vi.fn> }[] = []
  const updater = {
    autoDownload: true,
    autoInstallOnAppQuit: true,
    allowDowngrade: true,
    allowPrerelease: true,
    checkForUpdates: vi.fn(() => {
      const d = deferred<CheckResult>()
      checks.push(d)
      return d.promise
    }),
    downloadUpdate: vi.fn(() => {
      const d = deferred<unknown>()
      downloads.push(d)
      return d.promise
    }),
    install: vi.fn(() => true),
    on: vi.fn((event: string, listener: (arg: never) => void) => {
      listeners[event] = listener
    })
  }
  let clock = opts.now ?? 1_000_000_000_000
  let timerSeq = 0
  const timers = new Map<number, { at: number; fn: () => void }>()
  const states: UpdateState[] = []
  const saved: UpdatePrefs[] = []
  const deps: UpdateManagerDeps = {
    mode: opts.mode ?? 'auto',
    updater: (opts.mode ?? 'auto') === 'off' ? null : (updater as unknown as UpdaterLike),
    currentVersion: '2.6.0',
    owner: 'MateusARJ',
    repo: 'MLAB',
    loadPrefs: () => ({ autoCheck: true, lastAutoCheckAt: null, ...opts.prefs }),
    savePrefs: (p) => saved.push(p),
    createCancellationToken: () => {
      const t = { cancel: vi.fn() }
      tokens.push(t)
      return t
    },
    openExternal: vi.fn(),
    now: () => clock,
    setTimeout: (fn, ms) => {
      const id = ++timerSeq
      timers.set(id, { at: clock + ms, fn })
      return id
    },
    clearTimeout: (id) => {
      timers.delete(id as number)
    },
    log: vi.fn(),
    onState: (s) => states.push(s)
  }
  const advance = (ms: number) => {
    clock += ms
    for (const [id, t] of [...timers]) {
      if (t.at <= clock) {
        timers.delete(id)
        t.fn()
      }
    }
  }
  const manager = new UpdateManager(deps)
  const available = (version = '2.7.0'): CheckResult => ({ updateInfo: { version }, cancellationToken: {} })
  const latest: CheckResult = { updateInfo: { version: '2.6.0' } }
  return {
    manager,
    updater,
    deps,
    listeners,
    checks,
    downloads,
    tokens,
    states,
    saved,
    advance,
    available,
    latest,
    last: () => manager.getState()
  }
}

describe('resolveUpdateMode (C-6006)', () => {
  const base = { autoUpdate: true, isPackaged: true }
  it.each([
    [{ ...base, platform: 'win32' as const }, 'auto'],
    [{ ...base, platform: 'linux' as const, appImage: '/opt/MLab.AppImage' }, 'auto'],
    [{ ...base, platform: 'linux' as const }, 'notify'],
    [{ ...base, platform: 'darwin' as const }, 'notify'],
    [{ ...base, platform: 'win32' as const, autoUpdate: false }, 'off'],
    [{ ...base, platform: 'win32' as const, isPackaged: false }, 'off'],
    [{ ...base, platform: 'freebsd' as const }, 'off']
  ])('%o → %s', (input, mode) => {
    expect(resolveUpdateMode(input)).toBe(mode)
  })
})

describe('releasePageUrl (C-6008)', () => {
  it('monta a página da tag da versão', () => {
    expect(releasePageUrl('MateusARJ', 'MLAB', '2.7.0')).toBe('https://github.com/MateusARJ/MLAB/releases/tag/v2.7.0')
  })
  it.each([undefined, '2.7', '2.7.0-beta', '../2.7.0', '2.7.0?x=1'])('cai em /latest com versão %s', (v) => {
    expect(releasePageUrl('MateusARJ', 'MLAB', v)).toBe('https://github.com/MateusARJ/MLAB/releases/latest')
  })
})

describe('isNewerVersion (RN-6001)', () => {
  it.each([
    ['2.7.0', '2.6.0', true],
    ['2.6.1', '2.6.0', true],
    ['3.0.0', '2.9.9', true],
    ['2.6.0', '2.6.0', false],
    ['2.5.9', '2.6.0', false],
    ['2.10.0', '2.9.0', true],
    ['2.7.0-beta', '2.6.0', false],
    [42, '2.6.0', false]
  ])('%s > %s = %s', (candidate, current, expected) => {
    expect(isNewerVersion(candidate, current)).toBe(expected)
  })
})

describe('UpdateManager', () => {
  it('configura o updater sem download, instalação ao sair, downgrade nem prerelease', () => {
    const h = createHarness()
    expect(h.updater.autoDownload).toBe(false)
    expect(h.updater.autoInstallOnAppQuit).toBe(false)
    expect(h.updater.allowDowngrade).toBe(false)
    expect(h.updater.allowPrerelease).toBe(false)
    expect(h.listeners['error']).toBeTypeOf('function')
  })

  it('verifica 2 s depois de iniciar (RF-6002, C-6003 revista)', () => {
    const h = createHarness()
    h.manager.start()
    h.advance(INITIAL_CHECK_DELAY_MS - 1)
    expect(h.updater.checkForUpdates).not.toHaveBeenCalled()
    h.advance(1)
    expect(h.updater.checkForUpdates).toHaveBeenCalledTimes(1)
    expect(h.last().status).toBe('checking')
  })

  it('usa 2 s e 1 h (C-6003 revista)', () => {
    expect(INITIAL_CHECK_DELAY_MS).toBe(2_000)
    expect(AUTO_CHECK_INTERVAL_MS).toBe(60 * 60 * 1000)
  })

  it('a verificação de partida ignora o intervalo (toda abertura verifica)', () => {
    const now = 1_000_000_000_000
    const h = createHarness({ now, prefs: { lastAutoCheckAt: now - 60_000 } })
    h.manager.start()
    h.advance(INITIAL_CHECK_DELAY_MS)
    expect(h.updater.checkForUpdates).toHaveBeenCalledTimes(1)
  })

  it('na volta ao dashboard só verifica com 1 h vencida', async () => {
    const now = 1_000_000_000_000
    const h = createHarness({ now, prefs: { lastAutoCheckAt: now - AUTO_CHECK_INTERVAL_MS + 60_000 } })
    h.manager.setRoomActive(true)
    h.manager.setRoomActive(false)
    expect(h.updater.checkForUpdates).not.toHaveBeenCalled()
    h.advance(60_000)
    h.manager.setRoomActive(true)
    h.manager.setRoomActive(false)
    expect(h.updater.checkForUpdates).toHaveBeenCalledTimes(1)
  })

  it('sala aberta antes dos 2 s: nada verifica; a volta ao dashboard segue o intervalo', () => {
    const now = 1_000_000_000_000
    const h = createHarness({ now, prefs: { lastAutoCheckAt: now - 60_000 } })
    h.manager.start()
    h.manager.setRoomActive(true)
    h.advance(INITIAL_CHECK_DELAY_MS)
    expect(h.updater.checkForUpdates).not.toHaveBeenCalled()
    h.manager.setRoomActive(false)
    expect(h.updater.checkForUpdates).not.toHaveBeenCalled()
  })

  it('não verifica sozinho com a preferência desligada (RF-6009)', () => {
    const h = createHarness({ prefs: { autoCheck: false } })
    h.manager.start()
    h.advance(INITIAL_CHECK_DELAY_MS)
    expect(h.updater.checkForUpdates).not.toHaveBeenCalled()
  })

  it('sem versão nova volta a idle e grava o horário da verificação automática', async () => {
    const h = createHarness()
    h.manager.start()
    h.advance(INITIAL_CHECK_DELAY_MS)
    h.checks[0].resolve(h.latest)
    await flush()
    expect(h.last()).toMatchObject({ status: 'idle' })
    expect(h.last().version).toBeUndefined()
    expect(h.saved.at(-1)?.lastAutoCheckAt).toBeTypeOf('number')
  })

  it('erro ou offline na verificação automática é silencioso (RF-6003)', async () => {
    const h = createHarness()
    h.manager.start()
    h.advance(INITIAL_CHECK_DELAY_MS)
    h.checks[0].reject(new Error('net::ERR_INTERNET_DISCONNECTED'))
    await flush()
    expect(h.last()).toEqual({ mode: 'auto', status: 'idle', autoCheck: true, roomActive: false })
    expect(h.saved).toHaveLength(0)
  })

  it('timeout de 30 s conta como falha silenciosa (C-6003)', async () => {
    const h = createHarness()
    h.manager.start()
    h.advance(INITIAL_CHECK_DELAY_MS)
    h.advance(CHECK_TIMEOUT_MS)
    await flush()
    expect(h.last().status).toBe('idle')
    expect(h.deps.log).toHaveBeenCalledWith(expect.stringContaining('excedeu'))
  })

  it('auto: versão nova → baixando com progresso → pronta (RF-6005, RF-6014)', async () => {
    const h = createHarness()
    h.manager.start()
    h.advance(INITIAL_CHECK_DELAY_MS)
    h.checks[0].resolve(h.available('2.7.0'))
    await flush()
    expect(h.updater.downloadUpdate).toHaveBeenCalledWith(h.tokens[0])
    expect(h.last()).toMatchObject({ status: 'downloading', version: '2.7.0', percent: 0 })

    const before = h.states.length
    h.listeners['download-progress']({ percent: 12.4 } as never)
    h.listeners['download-progress']({ percent: 12.9 } as never)
    expect(h.states.length).toBe(before + 1)
    expect(h.last().percent).toBe(12)

    h.downloads[0].resolve(['MLab-Setup-2.7.0.exe'])
    await flush()
    expect(h.last()).toMatchObject({ status: 'ready', version: '2.7.0' })
    expect(h.last().percent).toBeUndefined()
    expect(h.manager.canInstall()).toBe(true)
  })

  it('ignora versão que o updater oferece mas não é maior (RN-6001)', async () => {
    const h = createHarness()
    const result = await (async () => {
      const p = h.manager.checkNow()
      h.checks[0].resolve({ updateInfo: { version: '2.5.0' }, cancellationToken: {} })
      return p
    })()
    expect(result).toBe('latest')
    expect(h.updater.downloadUpdate).not.toHaveBeenCalled()
  })

  it('erro no download volta a idle e a próxima verificação tenta de novo (spec §8)', async () => {
    const h = createHarness()
    const p = h.manager.checkNow()
    h.checks[0].resolve(h.available())
    await p
    h.downloads[0].reject(new Error('ECONNRESET'))
    await flush()
    expect(h.last().status).toBe('idle')
    const p2 = h.manager.checkNow()
    h.checks[1].resolve(h.available())
    expect(await p2).toBe('available')
    expect(h.updater.downloadUpdate).toHaveBeenCalledTimes(2)
  })

  it('notify: só avisa, sem download, e abre a página da release (RF-6008)', async () => {
    const h = createHarness({ mode: 'notify' })
    const p = h.manager.checkNow()
    h.checks[0].resolve(h.available('2.7.0'))
    expect(await p).toBe('available')
    expect(h.updater.downloadUpdate).not.toHaveBeenCalled()
    expect(h.last()).toMatchObject({ mode: 'notify', status: 'available', version: '2.7.0' })
    expect(h.manager.canInstall()).toBe(false)
    expect(h.manager.openDownload()).toBe(true)
    expect(h.deps.openExternal).toHaveBeenCalledWith('https://github.com/MateusARJ/MLAB/releases/tag/v2.7.0')
  })

  it('openDownload fora de available não abre nada', () => {
    const h = createHarness({ mode: 'notify' })
    expect(h.manager.openDownload()).toBe(false)
    expect(h.deps.openExternal).not.toHaveBeenCalled()
  })

  describe('sala ativa (RF-6004)', () => {
    it('não verifica com sala ativa, e verifica ao voltar ao dashboard', () => {
      const h = createHarness()
      h.manager.start()
      h.manager.setRoomActive(true)
      h.advance(INITIAL_CHECK_DELAY_MS)
      expect(h.updater.checkForUpdates).not.toHaveBeenCalled()
      expect(h.last().roomActive).toBe(true)
      h.manager.setRoomActive(false)
      expect(h.updater.checkForUpdates).toHaveBeenCalledTimes(1)
    })

    it('cancela o download ao abrir a sala e retoma ao sair', async () => {
      const h = createHarness()
      const p = h.manager.checkNow()
      h.checks[0].resolve(h.available('2.7.0'))
      await p
      h.manager.setRoomActive(true)
      expect(h.tokens[0].cancel).toHaveBeenCalled()
      expect(h.last()).toMatchObject({ status: 'idle', roomActive: true })
      h.downloads[0].reject(new Error('cancelled'))
      await flush()
      expect(h.last().status).toBe('idle')

      h.manager.setRoomActive(false)
      expect(h.updater.downloadUpdate).toHaveBeenCalledTimes(2)
      expect(h.updater.checkForUpdates).toHaveBeenCalledTimes(1)
      expect(h.last()).toMatchObject({ status: 'downloading', version: '2.7.0' })
    })

    it('descarta uma verificação em andamento quando a sala abre', async () => {
      const h = createHarness()
      h.manager.start()
      h.advance(INITIAL_CHECK_DELAY_MS)
      h.manager.setRoomActive(true)
      h.checks[0].resolve(h.available())
      await flush()
      expect(h.updater.downloadUpdate).not.toHaveBeenCalled()
      expect(h.last().status).toBe('idle')
    })

    it('"Verificar agora" com sala retorna failed sem verificar', async () => {
      const h = createHarness()
      h.manager.setRoomActive(true)
      expect(await h.manager.checkNow()).toBe('failed')
      expect(h.updater.checkForUpdates).not.toHaveBeenCalled()
    })

    it('não oferece instalar com sala ativa', async () => {
      const h = createHarness()
      const p = h.manager.checkNow()
      h.checks[0].resolve(h.available())
      await p
      h.downloads[0].resolve([])
      await flush()
      h.manager.setRoomActive(true)
      expect(h.last().status).toBe('ready')
      expect(h.manager.canInstall()).toBe(false)
    })
  })

  describe('"Verificar agora" (RF-6010)', () => {
    it('registra latest, available e failed em lastManualResult', async () => {
      const h = createHarness({ mode: 'notify', prefs: { autoCheck: false } })
      let p = h.manager.checkNow()
      h.checks[0].resolve(h.latest)
      expect(await p).toBe('latest')
      expect(h.last().lastManualResult).toBe('latest')

      p = h.manager.checkNow()
      h.checks[1].reject(new Error('offline'))
      expect(await p).toBe('failed')
      expect(h.last().lastManualResult).toBe('failed')

      p = h.manager.checkNow()
      h.checks[2].resolve(h.available())
      expect(await p).toBe('available')
      expect(h.last().lastManualResult).toBe('available')
      expect(h.saved).toHaveLength(0)
    })

    it('com versão já encontrada responde available sem nova consulta', async () => {
      const h = createHarness({ mode: 'notify' })
      const p = h.manager.checkNow()
      h.checks[0].resolve(h.available())
      await p
      expect(await h.manager.checkNow()).toBe('available')
      expect(h.updater.checkForUpdates).toHaveBeenCalledTimes(1)
    })

    it('reaproveita a verificação automática em andamento', async () => {
      const h = createHarness()
      h.manager.start()
      h.advance(INITIAL_CHECK_DELAY_MS)
      const p = h.manager.checkNow()
      h.checks[0].resolve(h.latest)
      expect(await p).toBe('latest')
      expect(h.updater.checkForUpdates).toHaveBeenCalledTimes(1)
    })
  })

  describe('preferência (RF-6009)', () => {
    it('grava a preferência e só aceita booleano', () => {
      const h = createHarness()
      expect(h.manager.setAutoCheck('nao').autoCheck).toBe(true)
      expect(h.saved).toHaveLength(0)
      expect(h.manager.setAutoCheck(false).autoCheck).toBe(false)
      expect(h.saved.at(-1)).toEqual({ autoCheck: false, lastAutoCheckAt: null })
    })

    it('religar dispara a verificação se o intervalo venceu', () => {
      const h = createHarness({ prefs: { autoCheck: false } })
      h.manager.setAutoCheck(true)
      expect(h.updater.checkForUpdates).toHaveBeenCalledTimes(1)
    })
  })

  describe('installOnExit (C-6005)', () => {
    async function ready() {
      const h = createHarness()
      const p = h.manager.checkNow()
      h.checks[0].resolve(h.available())
      await p
      h.downloads[0].resolve([])
      await flush()
      return h
    }

    it('instala em silêncio, com reabrir conforme o pedido, uma única vez', async () => {
      const h = await ready()
      expect(h.manager.installOnExit({ runAfter: true })).toBe(true)
      expect(h.updater.install).toHaveBeenCalledWith(true, true)
      expect(h.manager.installOnExit({ runAfter: false })).toBe(false)
      expect(h.updater.install).toHaveBeenCalledTimes(1)
    })

    it('fecha sem reabrir quando runAfter é false', async () => {
      const h = await ready()
      h.manager.installOnExit({ runAfter: false })
      expect(h.updater.install).toHaveBeenCalledWith(true, false)
    })

    it('não instala fora de ready', () => {
      const h = createHarness()
      expect(h.manager.installOnExit({ runAfter: false })).toBe(false)
      expect(h.updater.install).not.toHaveBeenCalled()
    })

    it('erro do instalador não lança', async () => {
      const h = await ready()
      h.updater.install.mockImplementation(() => {
        throw new Error('spawn EACCES')
      })
      expect(h.manager.installOnExit({ runAfter: false })).toBe(false)
    })
  })

  describe('modo off (RF-6013)', () => {
    it('nada acontece e o estado é fixo', async () => {
      const h = createHarness({ mode: 'off' })
      h.manager.start()
      h.advance(INITIAL_CHECK_DELAY_MS)
      expect(await h.manager.checkNow()).toBe('failed')
      expect(h.manager.canInstall()).toBe(false)
      expect(h.manager.installOnExit({ runAfter: true })).toBe(false)
      expect(h.manager.openDownload()).toBe(false)
      h.manager.setRoomActive(true)
      expect(h.updater.checkForUpdates).not.toHaveBeenCalled()
      expect(h.updater.on).not.toHaveBeenCalled()
      expect(h.last()).toEqual({ mode: 'off', status: 'idle', autoCheck: true, roomActive: true })
    })
  })
})
