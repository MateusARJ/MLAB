import type { WebContents } from 'electron'

/**
 * Log da janela do professor no `mlab-main.log` (058/RF-5835, C-5816): avisos, erros e os eventos de transmissão
 * vão para o arquivo que o painel de diagnóstico mostra. O resto do console da janela continua só no console.
 */

/** Prefixos das mensagens de transmissão gravadas mesmo no nível info. */
export const TRANSMISSION_PREFIXES = ['[WebRTC Publisher]', '[Capture]'] as const

/** Níveis do `console-message` do Electron 31: 0 verbose, 1 info, 2 warning, 3 error. */
const LEVEL_NAMES = ['verbose', 'info', 'aviso', 'erro'] as const

const MAX_MESSAGE_CHARS = 2000

/**
 * Monta a linha do log a partir de uma mensagem do console da janela, ou devolve null quando ela não deve ser
 * gravada. Mascara `token=<valor>` e os segredos informados (ex.: a chave de host).
 */
export function formatWindowLog(level: number, message: string, secrets: readonly string[] = []): string | null {
  const text = String(message ?? '')
  const isTransmission = TRANSMISSION_PREFIXES.some((p) => text.includes(p))
  if (level < 2 && !isTransmission) return null

  let safe = text.replace(/(token=)[^&\s"']+/gi, '$1***')
  for (const secret of secrets) {
    if (secret && secret.length >= 8) safe = safe.split(secret).join('***')
  }
  safe = safe.replace(/[\r\n]+/g, ' ').trim()
  if (safe.length > MAX_MESSAGE_CHARS) safe = `${safe.slice(0, MAX_MESSAGE_CHARS)}…`
  const levelName = LEVEL_NAMES[level] ?? 'info'
  return `[Janela] [${levelName}] ${safe}`
}

/** Liga o console da janela ao log do app. */
export function attachWindowLog(
  contents: Pick<WebContents, 'on'>,
  log: (line: string) => void,
  secrets: readonly string[] = []
): void {
  contents.on('console-message', (_event: unknown, level: number, message: string) => {
    const line = formatWindowLog(level, message, secrets)
    if (line) log(line)
  })
}
