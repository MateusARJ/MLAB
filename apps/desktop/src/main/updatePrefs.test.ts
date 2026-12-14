import { describe, it, expect, vi } from 'vitest'
import { loadUpdatePrefs, saveUpdatePrefs, DEFAULT_UPDATE_PREFS, type PrefsFs } from './updatePrefs'

const FILE = '/dados/update.json'

function fakeFs(files: Record<string, string> = {}): PrefsFs & { files: Record<string, string> } {
  return {
    files,
    readFileSync: vi.fn((file: string) => {
      if (!(file in files)) throw Object.assign(new Error('ENOENT'), { code: 'ENOENT' })
      return files[file]
    }),
    writeFileSync: vi.fn((file: string, data: string) => {
      files[file] = data
    }),
    renameSync: vi.fn((from: string, to: string) => {
      files[to] = files[from]
      delete files[from]
    })
  }
}

describe('loadUpdatePrefs', () => {
  it('usa o padrão quando o arquivo não existe', () => {
    expect(loadUpdatePrefs(FILE, fakeFs())).toEqual({ autoCheck: true, lastAutoCheckAt: null })
  })

  it('lê a preferência e o horário gravados', () => {
    const fs = fakeFs({ [FILE]: '{"autoCheck":false,"lastAutoCheckAt":1765700000000}' })
    expect(loadUpdatePrefs(FILE, fs)).toEqual({ autoCheck: false, lastAutoCheckAt: 1765700000000 })
  })

  it.each([
    ['JSON inválido', '{autoCheck'],
    ['não objeto', '42'],
    ['null', 'null']
  ])('usa o padrão com %s', (_caso, content) => {
    expect(loadUpdatePrefs(FILE, fakeFs({ [FILE]: content }))).toEqual(DEFAULT_UPDATE_PREFS)
  })

  it('descarta campo de tipo errado e mantém o outro', () => {
    const fs = fakeFs({ [FILE]: '{"autoCheck":"nao","lastAutoCheckAt":-5}' })
    expect(loadUpdatePrefs(FILE, fs)).toEqual({ autoCheck: true, lastAutoCheckAt: null })
    const fs2 = fakeFs({ [FILE]: '{"autoCheck":false,"lastAutoCheckAt":"ontem"}' })
    expect(loadUpdatePrefs(FILE, fs2)).toEqual({ autoCheck: false, lastAutoCheckAt: null })
  })
})

describe('saveUpdatePrefs', () => {
  it('grava só os dois campos, por arquivo temporário e rename', () => {
    const fs = fakeFs()
    const prefs = { autoCheck: false, lastAutoCheckAt: 123, extra: 'x' } as never
    expect(saveUpdatePrefs(FILE, prefs, fs)).toBe(true)
    expect(fs.writeFileSync).toHaveBeenCalledWith(`${FILE}.tmp`, expect.any(String), 'utf-8')
    expect(fs.renameSync).toHaveBeenCalledWith(`${FILE}.tmp`, FILE)
    expect(JSON.parse(fs.files[FILE])).toEqual({ autoCheck: false, lastAutoCheckAt: 123 })
    expect(loadUpdatePrefs(FILE, fs)).toEqual({ autoCheck: false, lastAutoCheckAt: 123 })
  })

  it('não lança quando a gravação falha e registra no log', () => {
    const fs = fakeFs()
    fs.writeFileSync = vi.fn(() => {
      throw new Error('EACCES')
    })
    const log = vi.fn()
    expect(saveUpdatePrefs(FILE, { autoCheck: true, lastAutoCheckAt: null }, fs, log)).toBe(false)
    expect(log).toHaveBeenCalledWith(expect.stringContaining('EACCES'))
  })
})
