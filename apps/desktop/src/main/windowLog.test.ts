import { describe, it, expect, vi } from 'vitest'
import { attachWindowLog, formatWindowLog } from './windowLog'

describe('log da janela do professor (058/RF-5835)', () => {
  it('grava avisos, erros e eventos de transmissão; ignora o resto', () => {
    expect(formatWindowLog(3, 'Erro ao iniciar publicação WebRTC: x')).toBe('[Janela] [erro] Erro ao iniciar publicação WebRTC: x')
    expect(formatWindowLog(2, 'aviso qualquer')).toBe('[Janela] [aviso] aviso qualquer')
    expect(formatWindowLog(1, '[WebRTC Publisher] conexão ICE: connected')).toBe(
      '[Janela] [info] [WebRTC Publisher] conexão ICE: connected'
    )
    expect(formatWindowLog(1, '[Capture] Resolução capturada: 1920x1080 @ 30fps')).toContain('[Capture]')
    expect(formatWindowLog(1, 'log comum do React')).toBeNull()
    expect(formatWindowLog(0, 'verbose')).toBeNull()
  })

  it('mascara token e segredos, junta linhas e limita o tamanho', () => {
    const line = formatWindowLog(3, 'falha em ws://x/ws/rooms/1/signal?token=eyJabc.def&x=1 com chave-host-secreta\nlinha 2', [
      'chave-host-secreta'
    ])
    expect(line).not.toContain('eyJabc')
    expect(line).toContain('token=***')
    expect(line).not.toContain('chave-host-secreta')
    expect(line).not.toContain('\n')
    expect(formatWindowLog(3, 'x'.repeat(5000))!.length).toBeLessThan(2100)
  })

  it('liga o console-message da janela ao log', () => {
    let listener: ((e: unknown, level: number, message: string) => void) | undefined
    const contents = { on: vi.fn((_event: string, fn: any) => { listener = fn }) }
    const log = vi.fn()
    attachWindowLog(contents as any, log, ['segredo-longo-123'])
    expect(contents.on).toHaveBeenCalledWith('console-message', expect.any(Function))
    listener!({}, 1, 'ignorada')
    listener!({}, 3, 'erro com segredo-longo-123')
    expect(log).toHaveBeenCalledTimes(1)
    expect(log).toHaveBeenCalledWith('[Janela] [erro] erro com ***')
  })
})
