import { describe, it, expect } from 'vitest'
import { readFileSync } from 'fs'
import { resolve } from 'path'
import { readUpdateConfig } from './updateConfig'

const pkg = {
  mlab: { autoUpdate: true },
  build: { publish: { provider: 'github', owner: 'MateusARJ', repo: 'MLAB' } }
}

describe('readUpdateConfig', () => {
  it('lê a chave mlab.autoUpdate e o repositório do build.publish', () => {
    expect(readUpdateConfig(pkg)).toEqual({ autoUpdate: true, owner: 'MateusARJ', repo: 'MLAB' })
  })

  it('aceita autoUpdate false (edição HTTPS)', () => {
    expect(readUpdateConfig({ ...pkg, mlab: { autoUpdate: false } }).autoUpdate).toBe(false)
  })

  it.each([
    ['mlab.autoUpdate', { build: pkg.build }],
    ['mlab.autoUpdate', { ...pkg, mlab: { autoUpdate: 'true' } }],
    ['build.publish', { mlab: pkg.mlab }],
    ['build.publish', { ...pkg, build: { publish: [pkg.build.publish] } }],
    ['provider', { ...pkg, build: { publish: { ...pkg.build.publish, provider: 'generic' } } }],
    ['owner/repo', { ...pkg, build: { publish: { provider: 'github', owner: 'MateusARJ' } } }],
    ['owner/repo', { ...pkg, build: { publish: { provider: 'github', owner: ' ', repo: 'MLAB' } } }]
  ])('falha quando %s está errado', (field, broken) => {
    expect(() => readUpdateConfig(broken)).toThrow(field)
  })

  it('aceita o package.json real do desktop, com o updater ligado', () => {
    const real = JSON.parse(readFileSync(resolve(__dirname, '../../package.json'), 'utf-8'))
    expect(readUpdateConfig(real)).toEqual({ autoUpdate: true, owner: 'MateusARJ', repo: 'MLAB' })
  })
})
