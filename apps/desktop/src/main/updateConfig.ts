/**
 * Configuração da atualização automática lida do `apps/desktop/package.json` no build do main
 * (`define` `__MLAB_UPDATE_CONFIG__` em `electron.vite.config.ts`; 060/C-6007, C-6008).
 * Falha o build se algo faltar, para nenhuma edição sair com o updater ligado ou desligado por engano.
 */
export interface UpdateConfig {
  /** `mlab.autoUpdate`: `false` na edição HTTPS (ADR 0015 §5). */
  autoUpdate: boolean
  /** Dono do repositório das releases (`build.publish.owner`). */
  owner: string
  /** Repositório das releases (`build.publish.repo`). */
  repo: string
}

function fail(message: string): never {
  throw new Error(`apps/desktop/package.json: ${message} (060/C-6007)`)
}

function nonEmpty(value: unknown): value is string {
  return typeof value === 'string' && value.trim() !== ''
}

export function readUpdateConfig(pkg: unknown): UpdateConfig {
  const p = (pkg ?? {}) as {
    mlab?: { autoUpdate?: unknown }
    build?: { publish?: unknown }
  }

  const autoUpdate = p.mlab?.autoUpdate
  if (typeof autoUpdate !== 'boolean') fail('campo mlab.autoUpdate ausente ou não booleano')

  const publish = p.build?.publish as { provider?: unknown; owner?: unknown; repo?: unknown } | undefined
  if (!publish || typeof publish !== 'object' || Array.isArray(publish)) fail('campo build.publish ausente')
  if (publish.provider !== 'github') fail('build.publish.provider deve ser "github"')
  if (!nonEmpty(publish.owner) || !nonEmpty(publish.repo)) fail('build.publish.owner/repo ausentes ou vazios')

  return { autoUpdate, owner: publish.owner, repo: publish.repo }
}
