# Converge: Atualização automática do app do professor

Feature: `060-atualizacao-automatica-desktop`
Mode: READ-ONLY sobre o código (só este arquivo e o `tasks.md` são escritos)
Data: 2026-12-14
Commits avaliados: `26a5fd2` (ADR 0015) a T6015 (foco do popup), na branch `feat/atualizacao-automatica-desktop`
Status: OPEN — código entregue na `main` pelo PR #198 (2.7.0); restam as validações em outras plataformas (§2) e os
passos do responsável fora do código (§6)

## Entradas

- `spec.md` (RF-6001 a RF-6015), `clarify.md` (C-6001 a C-6011), `plan.md`, `tasks.md` (T6001 a T6014), ADR 0015
- contratos: `contracts/ipc-update.md`, `003-classroom-interaction/contracts/desktop-ipc.md`
- suítes (Node 26 local, Windows):
  - desktop `npx vitest run`: 46 arquivos, 539 testes verdes. As 3 falhas são do `createCursorMaskedTrack.test.ts`,
    que já falhava antes desta branch (`localStorage` do Node 26, issue #188).
  - web `npx vitest run`: 7 falhas, todas no `Room.test.tsx` (issue #188). A branch não toca em `apps/web`.
  - lint TypeScript (`turbo run lint` de types, desktop, web e ui): 4 de 4.
  - `go vet` não rodou: Go não está instalado nesta máquina; o backend está fora do escopo e o CI cobre.
  - `npm run spec:check` da 060: PASS.
- E2E local no Windows (T6010), com os builds de teste servidos em `127.0.0.1:8765`, sem publicar nada. Cada versão
  de teste veio de um `npm run bump -- patch` local, desfeito sem commit.

### Rodadas do E2E (log `%APPDATA%/@mlab/desktop/logs/mlab-main.log`)

| Rodada | De → para | O que foi verificado | Resultado |
|---|---|---|---|
| 0 | 2.6.0 (release sem `latest.yml`) | verificação contra o GitHub real | 404 do `latest.yml` silencioso; "Verificar agora" → falha; preferência liga/desliga e persiste |
| 1 | 2.6.0 → 2.6.1 | 10 s (código antigo), download, "Reiniciar e atualizar" | instala e reabre na 2.6.1; encerramento 8 ms antes do instalador; sem backend órfão; `ops.json` com o mesmo hash |
| 2 | 2.6.1 → 2.6.2 | código antigo não verificou sozinho (4 h desde 19:51), motivo do pedido de ritmo novo; "Verificar agora" | ok; a 2.6.2 (código novo) verificou **2 s** depois de abrir |
| 3 | 2.6.2 → 2.6.3 | popup em ~2,3 s; "Reiniciar e atualizar" | ok (o responsável clicou sem querer: ver §6) |
| 4 | 2.6.3 → 2.6.4 | popup, "Depois", fechar no X instala sem reabrir | ok; UAC ~8 s atrasado → C-6011 / T6014 |
| 5 | 2.6.4 → 2.6.5 (com `isAdminRightsRequired`) | fechar no X | `elevate.exe` 1 ms depois do encerramento, UAC rápido; instalada; `ops.json` intacto; sem backend órfão |

## 1. Requisitos atendidos

| Requisito | Evidência |
|---|---|
| RF-6001, RN-6001 | `updateManager.ts` (`allowPrerelease`/`allowDowngrade` falsos, `isNewerVersion` + `cancellationToken`); `updateManager.test.ts`; rodada 0 (o updater pediu `/releases/download/v2.6.0/latest.yml`, a Latest) |
| RF-6002 | `INITIAL_CHECK_DELAY_MS = 2_000`, `AUTO_CHECK_INTERVAL_MS = 1 h`, partida ignora o intervalo; testes; rodadas 2 a 5 (2 s) |
| RF-6003 | testes de erro/timeout; rodada 0 (404 sem nada na tela) |
| RF-6004 | `setRoomActive` (cancela, descarta verificação, retoma); testes; `main.ts` liga `set-active-room` |
| RF-6005 | rodadas 1 a 5 (download em segundo plano no Windows) |
| RF-6006 | `shutdown('update')` → `installOnExit({ runAfter: true })`; rodadas 1 a 3 |
| RF-6007 | `shutdown('before-quit')` → `installOnExit({ runAfter: false })`; `SIGINT`/`SIGTERM` não instalam; rodadas 4 e 5 |
| RF-6008 | `releasePageUrl`, `openDownload`; testes (macOS/.deb não testados em máquina real, ver §2) |
| RF-6009 | `updatePrefs.ts`; testes; rodada 0 (`update.json` gravado) |
| RF-6010 | "Verificar agora" no "Sobre"; testes; rodadas 0 e 2 |
| RF-6011 | hash do `ops.json` igual antes e depois das rodadas 1 e 5 |
| RF-6012 | `build-all.yml` (`release_files`, guarda `https-*`, passo de conferência); simulado em 4 casos; os builds locais geraram o `latest.yml` com `--publish never` |
| RF-6013 | `readUpdateConfig` + `resolveUpdateMode`; testes; o Rollup elimina o updater com `mlab.autoUpdate: false` |
| RF-6014 | `AppInfoFooter`; testes; rodadas 1 a 5 |
| RF-6015 | `UpdatePrompt`; testes; rodadas 3 a 5; foco inicial em "Depois" desde a T6015 (C-6010 revista, depois da rodada 3) |
| RNF-6001 | canais sem URL/caminho; `set-auto-check` só booleano; preload filtra o evento |
| RNF-6002 | `verifyUpdateCodeSignature: false`; `app-update.yml` instalado sem `publisherName`; download aceito pelo `sha512` |
| RNF-6004 | linhas `[Update]` no `mlab-main.log` em todas as rodadas |
| RNF-6005 | só `electron-updater` 6.1.9 exata |
| RNF-6006 | popup e "Sobre" com `role="dialog"`, `aria-modal`, foco inicial; progresso em texto |

## 2. Requisitos parcialmente atendidos

| Requisito | O que falta | Evidência |
|---|---|---|
| RF-6004 (E2E) | Cancelar ao abrir sala não foi visto no app real: o download local levou ~0,3 s | coberto por testes unitários |
| RF-6005/RF-6008 em Linux e macOS | AppImage, `.deb` e macOS sem máquina de teste | testes de `resolveUpdateMode`, notify e `openDownload`; conferir na primeira release real |
| RNF-6003 | O download diferencial não foi exercitado: o servidor de teste não tinha o `.blockmap` da versão anterior e o updater baixou o arquivo inteiro | numa release real o GitHub serve os `.blockmap` das duas versões |

## 3. Divergências (código ≠ spec/plan/contrato)

Nenhuma. A configuração do `autoUpdater` (`autoDownload`, `autoInstallOnAppQuit`, `allowDowngrade`,
`allowPrerelease`) fica no construtor do `UpdateManager`, e não no `main.ts` como dizia a T6005. A nota está na própria
task, e o comportamento é o especificado.

## 4. Código sem requisito

Nenhum.

## 5. Testes faltantes

Nenhum automatizável no escopo. Os itens do §2 dependem de outras plataformas ou de uma release real.

## 6. Pendências fora do código (responsável)

- **CI do PR (T6008):** confirmado no PR #198. As três pernas passaram no passo "Conferir os metadados de
  atualização", que achou `latest.yml`, `latest-linux.yml` e `latest-mac.yml`. Merge em 2026-12-14 (`2a5f015`).
- **Ruleset de tag `v*`** no GitHub (ADR 0015 §3): só o responsável cria; ninguém altera nem apaga.
- **Edição HTTPS:** no próximo rebase da `edicao/https-lan`, `"mlab": { "autoUpdate": false }` no
  `apps/desktop/package.json` da edição (C-6007, `docs/versionamento.md` §5).
- **Primeira release com a 060:** ela ainda é instalada à mão. O primeiro update automático real é o da release
  seguinte. Conferir `gh release view vX.Y.Z --json assets` (três `latest*.yml`) e um update real no Windows.
- **Máquina do E2E:** o MLab instalado é o build de teste 2.6.5, com o `app-update.yml` apontado para
  `127.0.0.1:8765`. Reinstale a versão oficial.

## 7. Desvios registrados

| Issue | Labels | Bloqueante? | Situação |
|---|---|---|---|
| #188 | bug, desvio, area:web | não | aberta; comentada com a evidência do desktop (`createCursorMaskedTrack.test.ts`) |

## 8. Impacto de versão

| Nível | Versão resultante | Justificativa |
|---|---|---|
| MINOR | 2.7.0 | Capacidade nova compatível: atualização automática, canais IPC e tipos novos por adição. Internet continua opcional; nenhum fluxo existente muda. |

## 9. Resultado

- [x] OPEN — há gaps registrados acima com encaminhamento definido.
- [ ] CONVERGED
