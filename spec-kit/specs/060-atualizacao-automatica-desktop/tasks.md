# Tasks: Atualização automática do app do professor

Feature: `060-atualizacao-automatica-desktop`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados; ADR 0015 aprovada
Status: DONE

Regras:
- `npm --prefix apps/desktop run test` e `npm run lint` verdes antes de marcar `[x]`;
- um commit atômico por task, com `Ref: T60xx`;
- branch `feat/atualizacao-automatica-desktop`.

### T6001 — Tipos de atualização e registro no inventário IPC
[x] T6001
Allowed Paths: `packages/types/src/index.ts`, `spec-kit/specs/003-classroom-interaction/contracts/desktop-ipc.md`
Prohibited Paths: `apps/**`, `packages/ui/**`, `package.json`, `.github/**`
Checks:
- [x] `UpdateMode`, `UpdateStatus`, `UpdateCheckResult`, `UpdateState` exportados de `@mlab/types`, iguais ao
  `contracts/ipc-update.md` (C-6002).
- [x] Canais `update:get-state`, `update:check-now`, `update:install-now`, `update:open-download`,
  `update:set-auto-check` (Renderer → Main) e `update:state` (Main → Renderer) nas tabelas do `desktop-ipc.md`,
  "em vigor desde 060 (T6001)", com referência ao contrato da 060; `UpdateState` na lista de tipos das Regras.
- [x] `npm run build` (types) e lint dos pacotes TypeScript verdes (`go vet` sem Go local; backend fora do escopo, coberto pelo CI).

### T6002 — Dependência e configuração de build
[x] T6002
Depends On: T6001
Allowed Paths: `apps/desktop/package.json`, `package-lock.json`, `apps/desktop/electron.vite.config.ts`,
`apps/desktop/src/main/updateConfig.ts`, `apps/desktop/src/main/updateConfig.test.ts`
Prohibited Paths: `apps/desktop/src/renderer/**`, `apps/desktop/src/main/main.ts`, `apps/web/**`, `apps/backend/**`,
`packages/**`, `.github/**`
Checks:
- [x] `electron-updater` `6.1.9` exata em `dependencies` do `apps/desktop`; `package-lock.json` atualizado só com ela
  e suas transitivas (C-6009).
- [x] `"mlab": { "autoUpdate": true }` no topo do `apps/desktop/package.json`; `build.win.verifyUpdateCodeSignature:
  false` (C-6007, ADR 0015 §3).
- [x] `readUpdateConfig(pkg)` devolve `{ autoUpdate, owner, repo }` e lança erro se `mlab.autoUpdate` não for booleano
  ou se `build.publish` não for o provider `github` com `owner`/`repo`; testes vitest cobrem os casos.
- [x] `define` `__MLAB_UPDATE_CONFIG__` no build do main.
- [x] `npm --prefix apps/desktop run build` gera o `out/main` sem erro.

### T6003 — Preferência persistida (`update.json`)
[x] T6003
Depends On: T6002
Allowed Paths: `apps/desktop/src/main/updatePrefs.ts`, `apps/desktop/src/main/updatePrefs.test.ts`
Prohibited Paths: `apps/desktop/src/main/main.ts`, `apps/desktop/src/renderer/**`, `apps/desktop/package.json`,
`packages/**`, `apps/web/**`, `apps/backend/**`
Checks:
- [x] `loadUpdatePrefs(file, fs)` devolve `{ autoCheck: true, lastAutoCheckAt: null }` com arquivo ausente, JSON
  inválido ou campos de tipo errado (RN-6002).
- [x] `saveUpdatePrefs(file, prefs, fs)` grava só `autoCheck` e `lastAutoCheckAt`, em arquivo temporário + `rename`;
  falha de gravação não lança (log).
- [x] Testes vitest com `fs` falso.

### T6004 — `UpdateManager` (máquina de estados)
[x] T6004
Depends On: T6003
Allowed Paths: `apps/desktop/src/main/updateManager.ts`, `apps/desktop/src/main/updateManager.test.ts`
Prohibited Paths: `apps/desktop/src/main/main.ts`, `apps/desktop/src/main/preload.ts`, `apps/desktop/src/renderer/**`,
`apps/desktop/package.json`, `packages/**`, `apps/web/**`, `apps/backend/**`
Checks:
- [x] `resolveUpdateMode` segue a tabela da C-6006 (off: não empacotado ou `autoUpdate` false; auto: win32 e Linux com
  `APPIMAGE`; notify: Linux sem `APPIMAGE` e darwin).
- [x] `releasePageUrl` monta `/releases/tag/v<versão>` e cai em `/releases/latest` com versão fora de `^\d+\.\d+\.\d+$`
  (C-6008).
- [x] Atraso de 10 s, intervalo de 4 h contado de `lastAutoCheckAt`, timeout de 30 s, preferência desligada não
  verifica (RF-6002, RF-6003, RF-6009; C-6003).
- [x] Offline/erro/timeout → `idle`, sem `lastManualResult` na automática; "verificar agora" → `latest`/`available`/
  `failed` (RF-6003, RF-6010).
- [x] `auto`: versão nova → `downloading` com percent inteiro (1 envio por ponto) → `ready`; `notify`: `available`,
  sem `downloadUpdate` (RF-6005, RF-6008, RF-6014).
- [x] Sala ativa: não verifica, cancela o token de download, volta a `idle` e retoma o download ao sair da sala;
  `checkNow` com sala → `failed` sem verificar (RF-6004).
- [x] `canInstall` só em `ready` sem sala; `installOnExit({ runAfter })` chama `install(true, runAfter)` uma única vez
  e só em `ready` (C-6005).
- [x] `openDownload` só em `available`, com a URL da `releasePageUrl` (RF-6008).
- [x] `mode: 'off'`: nenhuma chamada ao updater, estado fixo, `checkNow` → `failed` (RF-6013).
- [x] Erro durante o download → `idle`; a próxima verificação tenta de novo (spec §8).
- [x] Testes vitest com updater falso e timers falsos cobrindo os itens acima.

### T6005 — Integração no main, canais IPC e preload
[x] T6005
Depends On: T6004
Allowed Paths: `apps/desktop/src/main/main.ts`, `apps/desktop/src/main/preload.ts`, `apps/desktop/src/test/setup.ts`
Prohibited Paths: `apps/desktop/src/renderer/**`, `apps/desktop/src/main/updateManager.ts`,
`apps/desktop/package.json`, `packages/**`, `apps/web/**`, `apps/backend/**`, `.github/**`
Checks:
- [x] `require('electron-updater')` tardio e protegido só com modo ≠ `off`; falha → `off` + log `[Update]`.
- [x] `autoDownload = false`, `autoInstallOnAppQuit = false`, `allowDowngrade = false`, `allowPrerelease = false`,
  `logger` ligado ao `logApp` (C-6005, RN-6001, RF-6001, RNF-6004). Os quatro valores são aplicados no construtor
  do `UpdateManager` (coberto pelo `updateManager.test.ts`); o main liga o `logger`.
- [x] Manager criado no `whenReady` depois de `createWindow()`; `start()` chamado; `onState` envia `update:state` à
  janela principal.
- [x] `set-active-room` chama `setRoomActive` (RF-6004).
- [x] Handlers `update:*` conforme o contrato (sem parâmetros, exceto `set-auto-check` booleano validado).
- [x] `preload.ts`: `getUpdateState`, `checkForUpdatesNow`, `installUpdateNow`, `openUpdateDownload`,
  `setUpdateAutoCheck`, `onUpdateState` (filtra payload inválido), tipados por `@mlab/types`.
- [x] Mock dos métodos novos em `src/test/setup.ts`; `getUpdateState` devolve `mode: 'off'` por padrão, para os
  testes das páginas (fora do escopo) não mudarem.

### T6006 — Instalação pelo encerramento único
[x] T6006
Depends On: T6005
Allowed Paths: `apps/desktop/src/main/main.ts`
Prohibited Paths: `apps/desktop/src/main/updateManager.ts`, `apps/desktop/src/renderer/**`, `apps/desktop/installer/**`,
`apps/desktop/package.json`, `packages/**`, `apps/web/**`, `apps/backend/**`
Checks:
- [x] `shutdown(reason)` chama `installOnExit({ runAfter })` imediatamente antes de `app.exit(0)` no fim normal e no
  timeout de 8 s: `runAfter = true` com `'update'`, `false` com `'before-quit'`; `SIGINT`/`SIGTERM` não instalam
  (C-6005, RF-6006, RF-6007).
- [x] `update:install-now` só inicia `shutdown('update')` quando `canInstall()`; retorna boolean.
- [x] Log `[Update]` do pedido de instalação.
- [x] Encerramento sem atualização pronta igual ao de hoje (testes existentes verdes).

### T6007 — Rodapé e "Sobre" com o estado da atualização
[x] T6007
Depends On: T6005
Allowed Paths: `apps/desktop/src/renderer/hooks/useUpdateState.ts`,
`apps/desktop/src/renderer/hooks/useUpdateState.test.ts`, `apps/desktop/src/renderer/components/AppInfoFooter.tsx`,
`apps/desktop/src/renderer/components/AppInfoFooter.test.tsx`
Prohibited Paths: `apps/desktop/src/main/**`, `apps/desktop/src/renderer/pages/**`,
`apps/desktop/src/renderer/services/**`, `apps/desktop/package.json`, `packages/**`, `apps/web/**`
Checks:
- [x] `useUpdateState` lê o estado inicial e se inscreve em `onUpdateState`; falha do IPC → `null` (nada muda na UI).
- [x] Rodapé: "Baixando a versão X.Y.Z… NN%", "Versão X.Y.Z pronta · Reiniciar e atualizar", "Versão X.Y.Z disponível
  · Baixar"; nada a mais nos outros estados, com `mode: 'off'` ou com `roomActive` (C-6001, RF-6014).
- [x] "Reiniciar e atualizar" chama `installUpdateNow`; "Baixar" chama `openUpdateDownload`.
- [x] "Sobre": "Verificar agora" (desabilitado enquanto `checking`), mensagem do resultado ("Você está na versão mais
  recente", "Versão X.Y.Z disponível", "Não foi possível verificar") e caixa "Verificar atualizações
  automaticamente"; nada disso com `mode: 'off'` (RF-6010, RF-6009).
- [x] Botões e caixa alcançáveis pelo teclado; progresso em texto (RNF-6006).
- [x] Testes da 021 continuam verdes; testes novos para cada estado.

### T6008 — Metadados de atualização na release
[x] T6008
Depends On: T6002
Allowed Paths: `.github/workflows/build-all.yml`
Prohibited Paths: `apps/**`, `packages/**`, `scripts/**`, `.github/workflows/*` exceto `build-all.yml`
Checks:
- [x] `release_files`: `apps/desktop/dist/latest.yml` (Windows), `apps/desktop/dist/latest-linux.yml` (Linux),
  `apps/desktop/dist/latest-mac.yml` (macOS) (RF-6012).
- [x] Passo de envio: em tag `https-*` descarta os `latest*.yml`; fora dela falha se o `latest*.yml` da perna não
  existir (plan §9). Simulado localmente nos 4 casos (com/sem yml, tag `https-*`, sem instalador).
- [x] Passo "Conferir os metadados de atualização" roda também em PR e falha sem `latest*.yml`.
- [x] CI do PR verde nas três pernas; o log de build mostra o `latest*.yml` gerado em cada uma (PR #198: passo
  "Conferir os metadados de atualização" com `latest.yml`, `latest-linux.yml` e `latest-mac.yml`).

### T6009 — Documentação do fluxo de release
[x] T6009
Depends On: T6008
Allowed Paths: `docs/versionamento.md`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`, `spec-kit/docs/adrs/**`
Checks:
- [x] §5 explica que publicar a release (sair do rascunho como Latest) passa a oferecer a versão aos professores
  (ADR 0015).
- [x] Registra que o rebase da `edicao/https-lan` precisa de `mlab.autoUpdate: false` (C-6007).

### T6012 — Ritmo de verificação revisto
[x] T6012
Depends On: T6004
Allowed Paths: `apps/desktop/src/main/updateManager.ts`, `apps/desktop/src/main/updateManager.test.ts`,
`apps/desktop/src/main/main.ts` (só o comentário do ritmo junto do `start()`)
Prohibited Paths: `apps/desktop/src/renderer/**`, `apps/desktop/package.json`,
`packages/**`, `apps/web/**`, `apps/backend/**`
Checks:
- [x] Verificação de partida 2 s depois de `start()`, sempre, ignorando `lastAutoCheckAt` (C-6003 revista, RF-6002).
- [x] Volta ao dashboard verifica só com 1 h vencida desde `lastAutoCheckAt`.
- [x] Sala ativa antes dos 2 s: nada verifica; ao sair, vale a regra da volta ao dashboard.
- [x] Preferência desligada continua impedindo as duas verificações automáticas.
- [x] Testes do `updateManager.test.ts` atualizados para 2 s / 1 h.

### T6013 — Popup de atualização
[x] T6013
Depends On: T6007
Allowed Paths: `apps/desktop/src/renderer/components/UpdatePrompt.tsx`,
`apps/desktop/src/renderer/components/UpdatePrompt.test.tsx`, `apps/desktop/src/renderer/components/AppInfoFooter.tsx`,
`apps/desktop/src/renderer/components/AppInfoFooter.test.tsx`, `apps/desktop/src/renderer/hooks/useUpdateState.ts`,
`apps/desktop/src/renderer/hooks/useUpdateState.test.ts`
Prohibited Paths: `apps/desktop/src/main/**`, `apps/desktop/src/renderer/pages/**`,
`apps/desktop/src/renderer/services/**`, `apps/desktop/package.json`, `packages/**`, `apps/web/**`
Checks:
- [x] Popup em `ready` (auto) com "Reiniciar e atualizar" e "Depois", e em `available` (notify) com "Baixar" e
  "Depois", com os textos da C-6010 (RF-6015).
- [x] Não aparece com `roomActive`, com `mode: 'off'`, nos outros estados nem com o "Sobre" aberto; some se a sala
  abrir com ele visível.
- [x] "Depois" e Esc fecham; a mesma versão não reaparece nesta execução, nem depois de trocar de tela (lembrança no
  módulo do hook); versão nova volta a mostrar.
- [x] `role="dialog"`, `aria-modal`, título rotulado, foco no botão principal (RNF-6006).
- [x] Testes da 021 e da T6007 continuam verdes.

### T6014 — UAC sem espera na instalação
[x] T6014
Depends On: T6006
Allowed Paths: `apps/desktop/package.json`
Prohibited Paths: `apps/desktop/src/**`, `apps/desktop/installer/**`, `packages/**`, `apps/web/**`, `apps/backend/**`,
`.github/**`
Checks:
- [x] `build.nsis.packElevateHelper: true` (C-6011).
- [x] Build Windows gera `latest.yml` com `isAdminRightsRequired: true`, e o `elevate.exe` continua em `resources/`.
- [x] E2E: ao instalar uma versão com a marca, o log mostra `isAdminRightsRequired is set to true` e nenhum `EACCES`;
  o UAC aparece logo depois do encerramento. Confirmado no E2E 2.6.4 → 2.6.5: `elevate.exe` lançado 1 ms depois do
  encerramento (antes: 7–8 s).

### T6010 — Validação E2E local
[x] T6010
Depends On: T6006, T6007, T6008, T6012, T6013, T6014
Allowed Paths: `spec-kit/specs/060-atualizacao-automatica-desktop/converge.md`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`
Checks:
- [x] Instalar a versão N (`npm run make:win`, desta branch). Gerar a N+1 com um `npm run bump -- patch` local,
  descartado depois sem commit. Servir o `dist/` da N+1 localmente e apontar o `resources/app-update.yml` instalado
  para `provider: generic` local (sem publicar nada).
- [x] Aviso → download → "Reiniciar e atualizar" → app abre na N+1 (RF-6005, RF-6006).
- [x] Popup aparece com a versão pronta; "Depois" fecha e não volta; rodapé mantém a ação (RF-6015).
- [x] Verificação 2 s depois da abertura (RF-6002).
- [x] Com a N+1 pronta, fechar o app instala sem reabrir (RF-6007).
- [x] Sem backend órfão; `ops.json` preservado (RF-6011).
- [x] Sem rede: nada aparece (RF-6003; rodada 0, 404 silencioso). Abrir sala durante o download: não observável no
  E2E local (download de ~0,3 s); coberto pelos testes unitários e registrado no `converge.md` §2 (RF-6004).
- [x] Resultado, evidências e o que não puder ser testado (macOS, AppImage) registrados no `converge.md`.

### T6015 — Foco inicial do popup em "Depois"
[x] T6015
Depends On: T6013
Allowed Paths: `apps/desktop/src/renderer/components/UpdatePrompt.tsx`,
`apps/desktop/src/renderer/components/UpdatePrompt.test.tsx`
Prohibited Paths: `apps/desktop/src/main/**`, `apps/desktop/src/renderer/pages/**`, `apps/desktop/package.json`,
`packages/**`, `apps/web/**`
Checks:
- [x] Ao abrir, o foco fica em "Depois"; Enter nele só fecha o popup, sem chamar a instalação (C-6010 revista).
- [x] "Reiniciar e atualizar" e "Baixar" continuam funcionando pelo clique e pelo Tab.

### T6011 — Versão MINOR
[x] T6011
Depends On: T6001–T6015
Allowed Paths: `package.json`, `package-lock.json`, `apps/*/package.json`, `packages/*/package.json` (só via
`npm run bump -- minor`)
Prohibited Paths: qualquer outro arquivo
Checks:
- [x] `npm run bump -- minor` e `npm run version:check` verdes; commit `chore(release): versao X.Y.0` como último do
  PR.
