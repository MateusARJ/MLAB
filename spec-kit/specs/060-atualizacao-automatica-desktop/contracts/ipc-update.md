# Contract: IPC da atualização automática do app desktop

Status: READY
Feature: `060-atualizacao-automatica-desktop` (ADR 0015; C-6002)

## Purpose

Levar ao renderer o estado da atualização do app e permitir que o professor peça as ações (verificar, instalar,
baixar, ligar/desligar a verificação automática) sem que o renderer acesse o updater, URLs ou o sistema de arquivos.
Os canais são registrados também no inventário único `003-classroom-interaction/contracts/desktop-ipc.md`.

## Producer

Processo main (`apps/desktop/src/main/updateManager.ts`, ligado em `main.ts`).

## Consumer

Renderer do app desktop (`hooks/useUpdateState.ts`, `components/AppInfoFooter.tsx`), pela ponte `preload.ts`
(`window.electronAPI`).

## Transport

Internal (Electron IPC: `ipcRenderer.invoke` / `webContents.send`).

## Tipos (`packages/types`)

```ts
/** Como o recurso funciona nesta instalação (C-6006). */
export type UpdateMode = 'auto' | 'notify' | 'off';

/** Situação atual (spec §8). */
export type UpdateStatus =
  | 'idle'        // nada a mostrar
  | 'checking'    // verificando
  | 'downloading' // auto: baixando a versão `version`
  | 'ready'       // auto: versão `version` baixada, pronta para instalar
  | 'available';  // notify: versão `version` disponível para baixar

/** Resultado de "Verificar agora". */
export type UpdateCheckResult = 'latest' | 'available' | 'failed';

export interface UpdateState {
  mode: UpdateMode;
  status: UpdateStatus;
  /** Versão nova `MAJOR.MINOR.PATCH`; presente em downloading, ready e available. */
  version?: string;
  /** Progresso inteiro 0–100; presente só em downloading. */
  percent?: number;
  /** Preferência "Verificar atualizações automaticamente" (padrão true). */
  autoCheck: boolean;
  /** true enquanto há sala ativa: a UI não oferece ações (RF-6004). */
  roomActive: boolean;
  /** Último resultado de "Verificar agora" nesta execução; ausente até a primeira. */
  lastManualResult?: UpdateCheckResult;
}
```

Com `mode: 'off'` o estado é sempre `{ mode: 'off', status: 'idle', autoCheck, roomActive }` e nenhuma ação tem
efeito.

## Renderer → Main (`ipcRenderer.invoke`)

| API em `window.electronAPI` | Canal | Parâmetros | Retorno | Regra |
|---|---|---|---|---|
| `getUpdateState()` | `update:get-state` | nenhum | `UpdateState` | Sem efeito colateral |
| `checkForUpdatesNow()` | `update:check-now` | nenhum | `UpdateCheckResult` | Verifica na hora (ignora intervalo e preferência). `'failed'` sem verificar quando `mode` é `off` ou há sala ativa. Em `auto`, achar versão nova inicia o download |
| `installUpdateNow()` | `update:install-now` | nenhum | `boolean` | `true` só em `status: 'ready'` sem sala ativa; então o main inicia `shutdown('update')` (C-6005). Senão `false` e nada acontece |
| `openUpdateDownload()` | `update:open-download` | nenhum | `boolean` | `true` só em `status: 'available'`; o main abre a página da release (C-6008). Senão `false` |
| `setUpdateAutoCheck(enabled)` | `update:set-auto-check` | `boolean` | `UpdateState` | Valor não booleano é recusado (retorna o estado sem mudar). Persiste em `update.json` |

## Main → Renderer (`webContents.send` / `ipcRenderer.on`)

| API | Canal | Payload | Quando |
|---|---|---|---|
| `onUpdateState(cb)` → cancelar inscrição | `update:state` | `UpdateState` | A cada mudança de estado, para a janela principal. Progresso de download no máximo 1 envio por ponto percentual |

O preload só repassa ao `cb` um objeto com `mode` e `status` válidos (mesmo padrão do `backend:status`).

## Validation

- Nenhum canal recebe URL, caminho ou versão do renderer.
- `update:set-auto-check` aceita só `true`/`false`.
- `version` enviada ao renderer e usada na URL de download é validada como `^\d+\.\d+\.\d+$` (C-6008).

## Authorization

Canais internos do app do professor, sem backend. Ações perigosas (instalar) exigem estado `ready` e ausência de sala
ativa, verificados no main, não na UI.

## Errors

| Situação | Retorno / evento | Ação do renderer |
|---|---|---|
| Offline, timeout, erro do updater na verificação automática | estado volta a `idle`; nada enviado além do estado | nada a mostrar |
| Falha em "Verificar agora" | `'failed'`; `lastManualResult: 'failed'` | "Não foi possível verificar" no "Sobre" |
| Erro no download | estado volta a `idle` | nada a mostrar |
| `install-now` fora de `ready` ou com sala | `false` | nada |

## Compatibility

- Versionamento: canais e tipos novos, adição compatível (MINOR, junto com a feature).
- Mudanças breaking: nenhuma; canais existentes intocados.

## Observability

Log do main (`mlab-main.log`) com prefixo `[Update]`: modo escolhido, início e resultado de cada verificação,
início/progresso a cada 25%/cancelamento/fim do download, pedido de instalação e motivo de recusa.
