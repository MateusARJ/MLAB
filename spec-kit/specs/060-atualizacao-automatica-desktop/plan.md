# Plan: Atualização automática do app do professor

Feature: `060-atualizacao-automatica-desktop`
Status: READY
Spec: `./spec.md`
Clarify: `./clarify.md` (C-6001 a C-6010; C-6001 e C-6003 revistas depois do E2E)
ADR: `spec-kit/docs/adrs/0015-atualizacao-automatica-pelo-github-releases.md`
Contrato: `./contracts/ipc-update.md`

## 1. Summary

```text
apps/desktop/package.json ── mlab.autoUpdate, build.publish ──(build: define __MLAB_UPDATE_CONFIG__)──┐
                                                                                                    ▼
main.ts ── whenReady ──► UpdateManager(deps) ◄── electron-updater (autoUpdater, só se mode ≠ off)
   │  set-active-room ───► setRoomActive()          │  userData/update.json (updatePrefs)
   │  update:* (IPC) ─────► checkNow / setAutoCheck / openDownload / canInstall
   │  shutdown(reason) ──► … sala → overlay → backend → installOnExit({runAfter}) → app.exit(0)
   └─ webContents.send('update:state') ──► preload.onUpdateState ──► useUpdateState()
                                                                        └─► AppInfoFooter (rodapé + "Sobre")
                                                                              └─► UpdatePrompt (popup, C-6010)
.github/workflows/build-all.yml ── release_files + latest*.yml (exceto tags https-*)
```

1. `packages/types`: `UpdateMode`, `UpdateStatus`, `UpdateCheckResult`, `UpdateState` (contrato).
2. `apps/desktop/package.json`: `electron-updater` 6.1.9 exata em `dependencies`; `mlab: { autoUpdate: true }` no
   topo; `build.win.verifyUpdateCodeSignature: false`.
3. `src/main/updateConfig.ts`: `readUpdateConfig(pkg)` → `{ autoUpdate, owner, repo }`, validado (falha o build),
   usado pelo `electron.vite.config.ts` para o `define` `__MLAB_UPDATE_CONFIG__` (padrão do `readAppMeta`, 021).
4. `src/main/updatePrefs.ts`: lê/grava `userData/update.json` (`{ autoCheck, lastAutoCheckAt }`). Arquivo ausente
   ou inválido → padrão (`autoCheck: true`, sem horário). Gravação atômica (arquivo temporário + `rename`).
5. `src/main/updateManager.ts`: máquina de estados da spec §8, com dependências injetadas (padrão de
   `backendManager.ts`): updater (subconjunto tipado da API do `electron-updater`), fábrica de `CancellationToken`,
   plataforma, `isPackaged`, `APPIMAGE`, config, prefs, relógio e timers, `openExternal`, log e `onState`. Funções
   puras exportadas: `resolveUpdateMode(...)` (C-6006) e `releasePageUrl(owner, repo, version)` (C-6008).
6. `main.ts`: cria o manager no `whenReady` depois de `createWindow()`; carrega `electron-updater` com `require`
   tardio só quando o modo não é `off`; liga `set-active-room`; registra os canais `update:*`; `shutdown(reason)`
   chama `installOnExit` antes de `app.exit(0)` (C-6005).
7. `preload.ts` e `src/test/setup.ts`: API nova e mock.
8. Renderer: `hooks/useUpdateState.ts` (estado inicial por `getUpdateState` + inscrição em `onUpdateState`);
   `AppInfoFooter.tsx` ganha o segmento de atualização e, no "Sobre", "Verificar agora", a mensagem do resultado e a
   caixa da preferência (C-6001). `components/UpdatePrompt.tsx`: popup de versão pronta/disponível, renderizado
   pelo `AppInfoFooter`, com "Depois" lembrado por versão no escopo do módulo do hook (C-6010).
9. `.github/workflows/build-all.yml`: `latest*.yml` nos `release_files`; o passo de envio descarta `latest*.yml` em
   tags `https-*`.
10. `docs/versionamento.md` §5: publicar a release passa a atualizar os professores; a edição HTTPS precisa de
    `mlab.autoUpdate: false` no rebase.

## 2. Technical Context

| Item | Decisão | Ref |
|---|---|---|
| Updater | `electron-updater` 6.1.9, provider `github` já configurado em `build.publish` | C-6009, ADR 0015 |
| Modo | `resolveUpdateMode({ autoUpdate, isPackaged, platform, appImage })` | C-6006 |
| `autoDownload` / `autoInstallOnAppQuit` | ambos `false`; o manager chama `downloadUpdate(token)` e `install(true, runAfter)` | C-6005, RF-6004 |
| Cancelamento | `CancellationToken.cancel()` ao entrar sala; retoma ao sair | RF-6004, C-6003 |
| Ritmo | 2 s após toda abertura; volta ao dashboard no máximo 1×/h; timeout 30 s; `lastAutoCheckAt` persistido | C-6003 revista |
| Popup | `UpdatePrompt` no `AppInfoFooter`; só em `ready`/`available`, sem sala, fora do "Sobre"; "Depois" por versão e execução | C-6010 |
| Persistência | `userData/update.json` (só `autoCheck` e `lastAutoCheckAt`) | ADR 0015 §4, RN-6002 |
| Download macOS/.deb | `shell.openExternal(releasePageUrl(...))`, URL montada no main | C-6008 |
| Edição HTTPS | `mlab.autoUpdate: false` → modo `off`, nada carregado | C-6007 |
| Log | `logApp('[Update] …')` no `mlab-main.log`; `autoUpdater.logger` ligado ao mesmo log | RNF-6004 |
| Testes | vitest: `updateConfig`, `updatePrefs`, `updateManager` (updater falso), `useUpdateState`, `AppInfoFooter` | §10 da spec |

## 3. Architecture — detalhes do `UpdateManager`

- `start()`: em `off`, nada. Senão agenda para 2 s a verificação automática de partida, que ignora o intervalo
  (C-6003 revista).
- `maybeAutoCheck({ ignoreInterval })`: só se `autoCheck`, sem sala e `status === 'idle'`; fora da partida, exige
  `now - lastAutoCheckAt ≥ 1 h`.
- Sala ativa antes dos 2 s: a verificação de partida vira a da volta ao dashboard (com o intervalo; como
  `lastAutoCheckAt` é de uma execução anterior, em geral já venceu).
- `check(kind)`: `checkForUpdates()` com timeout de 30 s.
  - Versão maior que a atual → `auto`: `downloadUpdate(token)` (`downloading`); `notify`: `available`.
  - Sem versão nova → `idle`.
  - Erro → `idle` + log.
  - Automática grava `lastAutoCheckAt`; manual grava `lastManualResult`.
- Eventos do updater usados: `download-progress` (percent inteiro, 1 envio por ponto), `update-downloaded` (`ready`),
  `error` (log; durante download → `idle`).
- `setRoomActive(true)`: cancela token e timer; um download em andamento volta a `idle`, marcando `resumeDownload`.
  `setRoomActive(false)`: com `resumeDownload` → `downloadUpdate` de novo; senão `maybeAutoCheck()`.
- `canInstall()`: `status === 'ready' && !roomActive`.
- `installOnExit({ runAfter })`: síncrono; só em `ready`; chama `updater.install(true, runAfter)` uma vez; retorna
  boolean.
- `openDownload()`: só em `available`; `openExternal(releasePageUrl(...))`.

`main.ts`:

- `shutdown(reason)` ganha `const installRunAfter = reason === 'update' ? true : reason === 'before-quit' ? false : null`.
- Nos dois pontos de `app.exit(0)` (fim normal e timeout de 8 s), se `installRunAfter !== null`, chama
  `updateManager?.installOnExit({ runAfter: installRunAfter })` antes.
- `update:install-now`: `if (!updateManager?.canInstall()) return false; void shutdown('update'); return true`.

## 4. Data Model

`update.json`: `{ "autoCheck": boolean, "lastAutoCheckAt": number | null }` (epoch ms). Nada mais.

## 5. Contracts

- `./contracts/ipc-update.md` (novo).
- `003-classroom-interaction/contracts/desktop-ipc.md`: linhas dos canais `update:*` e `UpdateState` nas Regras.

## 6. Security

- Updater só no main; renderer sem URL/caminho/versão nos parâmetros (RNF-6001).
- Integridade pelo `sha512` do `latest*.yml` via HTTPS do GitHub; verificação de publisher desligada (ADR 0015 §3).
- `openExternal` só com URL montada a partir da config do build e de versão validada por regex.
- Instalação exige `ready` e nenhuma sala ativa, verificado no main.
- `update.json` sem dado pessoal.

## 7. Performance and Observability

Sem meta de desempenho. Verificação: 2 requisições HTTPS pequenas (`/releases/latest` e o `.atom`) e o `latest*.yml`.
Download (~90 MB; diferencial no Windows) só fora da sala. Logs `[Update]` conforme o contrato.

## 8. Dependencies

- `electron-updater` **6.1.9** (exata, `dependencies` do `apps/desktop`). Transitivas já presentes ou pequenas
  (`builder-util-runtime` 9.2.4, `js-yaml`, `semver`, `fs-extra`, `lazy-val`, `lodash.*`, `tiny-typed-emitter`).

## 9. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| `latest*.yml` não gerado com `--publish never` em algum build | release sem metadados; ninguém atualiza | passo de envio falha se o glob de `latest*.yml` vier vazio (exceto `https-*`); conferir no CI do PR |
| UAC recusado (professor sem admin) | não atualiza | fica `ready` de novo na próxima abertura (cache do updater); opção de desligar |
| Instalador do NSIS fecha o app antes do fim do `shutdown()` | encerramento gracioso cortado | `install` só é chamado depois de sala, overlay e backend encerrados (C-6005) |
| `require('electron-updater')` falha (pacote não empacotado) | app não abre | `require` dentro de `try`; falha → modo `off` + log |
| Edição HTTPS rebaseada sem `mlab.autoUpdate: false` | edição oferece o instalador principal | `docs/versionamento.md` §5 e `converge.md` registram o passo; o build exige a chave (falha se ausente) |
| Release ruim publicada | espalha sozinha | rascunho até os 3 builds passarem; nova release corrige |
| UAC ~8 s atrasado (tentativa direta sem admin antes do `elevate.exe`) | professor acha que travou | `nsis.packElevateHelper: true` grava `isAdminRightsRequired` no `latest.yml` (C-6011, T6014) |
| Atom feed sem a tag Latest (muitas releases depois) | verificação falha | o MLab publica poucas releases; erro é silencioso |

## 9a. Impacto de versão previsto

**MINOR**: capacidade nova compatível (US/RF novos, canais IPC e tipos novos por adição). Internet continua opcional e
nada existente muda de comportamento. Último commit: `npm run bump -- minor`.

## Scope Lock

### IN

- tipos de atualização em `packages/types`;
- dependência `electron-updater`, chave `mlab.autoUpdate` e `verifyUpdateCodeSignature: false` no `package.json` do
  desktop;
- `updateConfig`, `updatePrefs`, `updateManager` no main, com testes;
- integração no `main.ts` (início, sala ativa, canais IPC, `shutdown`);
- API no `preload.ts` e mock de teste;
- hook `useUpdateState` e `AppInfoFooter` (rodapé e "Sobre");
- popup `UpdatePrompt` (C-6010);
- `latest*.yml` na release (workflow);
- contrato IPC (060 e inventário da 003);
- `docs/versionamento.md` §5;
- incremento MINOR.

### OUT

- assinatura de código; instalação no macOS e no `.deb`; rollout gradual; canais beta; downgrade;
- mudança de `perMachine`, `appId`, `productName`;
- web dos alunos, backend, tela da sala;
- ruleset de tag no GitHub e mudanças na branch `edicao/https-lan` (registradas no `converge.md` como passos do
  responsável).

### Allowed Paths

- `packages/types/src/index.ts`
- `apps/desktop/package.json`, `package-lock.json`
- `apps/desktop/electron.vite.config.ts`
- `apps/desktop/src/main/updateConfig.ts`, `apps/desktop/src/main/updateConfig.test.ts`
- `apps/desktop/src/main/updatePrefs.ts`, `apps/desktop/src/main/updatePrefs.test.ts`
- `apps/desktop/src/main/updateManager.ts`, `apps/desktop/src/main/updateManager.test.ts`
- `apps/desktop/src/main/main.ts` (inclui o `declare const __MLAB_UPDATE_CONFIG__`, como o `__MLAB_APP_META__`),
  `apps/desktop/src/main/preload.ts`
- `apps/desktop/src/test/setup.ts`
- `apps/desktop/src/renderer/hooks/useUpdateState.ts`, `apps/desktop/src/renderer/hooks/useUpdateState.test.ts`
- `apps/desktop/src/renderer/components/AppInfoFooter.tsx`,
  `apps/desktop/src/renderer/components/AppInfoFooter.test.tsx`
- `apps/desktop/src/renderer/components/UpdatePrompt.tsx`,
  `apps/desktop/src/renderer/components/UpdatePrompt.test.tsx`
- `.github/workflows/build-all.yml`
- `docs/versionamento.md`
- `spec-kit/specs/003-classroom-interaction/contracts/desktop-ipc.md`
- `spec-kit/specs/060-atualizacao-automatica-desktop/**`
- só na tarefa de versão, via `npm run bump`: `package.json`, `package-lock.json`, `apps/*/package.json`,
  `packages/*/package.json`

### Prohibited Paths

- `apps/web/**`, `apps/backend/**`, `packages/ui/**`
- `apps/desktop/src/renderer/pages/**` (o rodapé já está nas duas telas pelo `AppInfoFooter`)
- `apps/desktop/src/renderer/services/**`
- `apps/desktop/installer/**`, `apps/desktop/tsconfig*.json`, `apps/desktop/vitest.config.ts`
- `scripts/**`
- `spec-kit/docs/adrs/**` (ADR 0015 já aprovada e corrigida na clarificação)
- `tasks.md` de outras features

### Dependencies

- `electron-updater` 6.1.9 (aprovada pela ADR 0015 §6 e C-6009). Nenhuma outra.

### Non-Goals

- avisar os alunos ou atualizar o web app em separado;
- atualizar durante a aula;
- tornar a internet obrigatória;
- garantir atualização sem administrador no Windows.

## 10. Espelho em `docs/requirements/`

Nenhum RF/RNF/RN existente em `docs/requirements/` trata de distribuição ou atualização do app; a feature não altera
nenhum deles. Nada a espelhar.

## 11. Constitution Check

- [x] Princípio I: spec READY, clarify CLOSED, ADR 0015 aprovada.
- [x] Princípio II: nenhuma operação do servidor nova; a ação de instalar é verificada no main (estado e sala).
- [x] Princípio III: SFU intocada.
- [x] Princípio IV: nenhuma meta de desempenho declarada.
- [x] Princípio V: contrato `ipc-update.md` + inventário da 003; tipos em `packages/types`.
- [x] Princípio VI: Scope Lock e paths por tarefa.
- [x] Princípio VII: cada módulo novo tem consumidor real (main e rodapé); sem abstração genérica de "providers".
- [ ] Princípio VIII: converge ao final.
- [x] Princípio IX/X: branch `feat/atualizacao-automatica-desktop`, PR pelo template.

## 12. Decision Log

| Data | Decisão | Ref |
|---|---|---|
| 2026-12-14 | GitHub Releases + `electron-updater`, sem assinatura | ADR 0015 |
| 2026-12-14 | Aviso no rodapé, controles no "Sobre" | C-6001 |
| 2026-12-14 | Tipos em `packages/types`, canais no inventário da 003 | C-6002 |
| 2026-12-14 | 10 s / 4 h / 30 s | C-6003 (substituída) |
| 2026-12-14 | 2 s em toda abertura / 1 h na volta ao dashboard / 30 s, depois do E2E | C-6003 revista |
| 2026-12-14 | Popup dentro do MLab quando a versão está pronta/disponível; rodapé mantido | C-6010, C-6001 revista |
| 2026-12-14 | `nsis.packElevateHelper: true` para o UAC sem espera | C-6011 |
| 2026-12-14 | Foco inicial do popup em "Depois" | C-6010 revista |
| 2026-12-14 | Aviso no macOS mantido | C-6004 |
| 2026-12-14 | Instalação chamada pelo `shutdown()`, nunca `quitAndInstall` | C-6005 |
| 2026-12-14 | Modo decidido pelo app; `.deb` em aviso | C-6006 |
| 2026-12-14 | `mlab.autoUpdate` no topo do `package.json` | C-6007 |
| 2026-12-14 | URL de download montada no main | C-6008 |
| 2026-12-14 | `electron-updater` 6.1.9 em `dependencies` | C-6009 |
