import * as nodeFs from 'fs'

/**
 * Preferência da atualização automática, gravada em `userData/update.json` (060/RN-6002, ADR 0015 §4).
 * Só a preferência e o horário da última verificação automática; nenhum dado pessoal.
 */
export interface UpdatePrefs {
  /** "Verificar atualizações automaticamente" (padrão `true`). */
  autoCheck: boolean
  /** Epoch ms da última verificação automática concluída, ou `null`. */
  lastAutoCheckAt: number | null
}

/** Subconjunto do `fs` usado aqui, injetável nos testes. */
export interface PrefsFs {
  readFileSync(file: string, encoding: 'utf-8'): string
  writeFileSync(file: string, data: string, encoding: 'utf-8'): void
  renameSync(from: string, to: string): void
}

export const DEFAULT_UPDATE_PREFS: Readonly<UpdatePrefs> = Object.freeze({ autoCheck: true, lastAutoCheckAt: null })

/** Lê as preferências; arquivo ausente, JSON inválido ou campo de tipo errado viram o padrão daquele campo. */
export function loadUpdatePrefs(file: string, fs: PrefsFs = nodeFs): UpdatePrefs {
  let raw: unknown
  try {
    raw = JSON.parse(fs.readFileSync(file, 'utf-8'))
  } catch {
    return { ...DEFAULT_UPDATE_PREFS }
  }
  const data = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>
  const last = data.lastAutoCheckAt
  return {
    autoCheck: typeof data.autoCheck === 'boolean' ? data.autoCheck : DEFAULT_UPDATE_PREFS.autoCheck,
    lastAutoCheckAt: typeof last === 'number' && Number.isFinite(last) && last >= 0 ? last : null
  }
}

/**
 * Grava as preferências em arquivo temporário e troca pelo definitivo (`rename`), para uma queda no meio não deixar
 * JSON pela metade. Falha não lança: vai para o `log` e o app segue com o valor em memória.
 */
export function saveUpdatePrefs(
  file: string,
  prefs: UpdatePrefs,
  fs: PrefsFs = nodeFs,
  log: (msg: string) => void = () => {}
): boolean {
  const data = JSON.stringify({ autoCheck: prefs.autoCheck, lastAutoCheckAt: prefs.lastAutoCheckAt })
  const tmp = `${file}.tmp`
  try {
    fs.writeFileSync(tmp, data, 'utf-8')
    fs.renameSync(tmp, file)
    return true
  } catch (err) {
    log(`[Update] Falha ao gravar ${file}: ${err}`)
    return false
  }
}
