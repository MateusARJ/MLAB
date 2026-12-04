import { describe, it, expect, vi } from 'vitest'

vi.mock('electron', () => ({ BrowserWindow: vi.fn() }))

import { isOpsShortcut, isBackendUrl, requestSetupToken, setupUrl, backendOrigin } from './opsShortcut'

const base = { type: 'keyDown', key: 'F12', control: true, shift: true, alt: true, meta: false }

describe('atalho do cadastro do painel (058/RF-5805)', () => {
  it('reconhece só Ctrl+Shift+Alt+F12 ao pressionar', () => {
    expect(isOpsShortcut(base)).toBe(true)
    expect(isOpsShortcut({ ...base, type: 'keyUp' })).toBe(false)
    expect(isOpsShortcut({ ...base, key: 'F11' })).toBe(false)
    expect(isOpsShortcut({ ...base, control: false })).toBe(false)
    expect(isOpsShortcut({ ...base, shift: false })).toBe(false)
    expect(isOpsShortcut({ ...base, alt: false })).toBe(false)
    expect(isOpsShortcut({ ...base, meta: true })).toBe(false)
  })

  it('aponta a janela só para o backend local', () => {
    expect(backendOrigin(8080)).toBe('http://127.0.0.1:8080')
    expect(setupUrl(8080, 'abc_DEF-1')).toBe('http://127.0.0.1:8080/abc_DEF-1/')
    expect(isBackendUrl('http://127.0.0.1:8080/xyz/', 8080)).toBe(true)
    expect(isBackendUrl('http://localhost:8080/xyz/', 8080)).toBe(false)
    expect(isBackendUrl('http://127.0.0.1:9090/', 8080)).toBe(false)
    expect(isBackendUrl('https://exemplo.com/', 8080)).toBe(false)
    expect(isBackendUrl('nao é url', 8080)).toBe(false)
  })

  it('pede o token com a chave de host e devolve null quando o backend recusa', async () => {
    const fetchOk = vi.fn(async () => ({ ok: true, json: async () => ({ token: 'tok-123', expires_at: 'x' }) }))
    expect(await requestSetupToken(8080, 'chave', fetchOk)).toBe('tok-123')
    expect(fetchOk).toHaveBeenCalledWith('http://127.0.0.1:8080/auth/ops-token', {
      method: 'POST',
      headers: { 'X-MLab-Host-Key': 'chave' }
    })

    const fetch404 = vi.fn(async () => ({ ok: false, json: async () => ({}) }))
    expect(await requestSetupToken(8080, 'chave', fetch404)).toBeNull()
    const fetchErro = vi.fn(async () => {
      throw new Error('offline')
    })
    expect(await requestSetupToken(8080, 'chave', fetchErro)).toBeNull()
    const fetchSemToken = vi.fn(async () => ({ ok: true, json: async () => ({}) }))
    expect(await requestSetupToken(8080, 'chave', fetchSemToken)).toBeNull()
  })
})
