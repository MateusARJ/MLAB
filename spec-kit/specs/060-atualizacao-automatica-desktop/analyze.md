# Analyze: Atualização automática do app do professor

Feature: `060-atualizacao-automatica-desktop`
Mode: READ-ONLY
Status: PASS
Data: 2026-12-14

## Entradas

- `spec.md` (READY), `clarify.md` (CLOSED, C-6001 a C-6009), `plan.md` (READY), `tasks.md`, `checklists/requirements.md`
- `contracts/ipc-update.md`, `003-classroom-interaction/contracts/desktop-ipc.md`
- `spec-kit/.specify/memory/constitution.md`, ADR 0015 (aprovada), ADRs 0005, 0011 e 0013

## 0. Revalidação de 2026-12-14 (depois do primeiro E2E)

O E2E de 2.6.0 → 2.6.1 passou (verificação, download, "Reiniciar e atualizar", sem backend órfão, `ops.json`
preservado). O responsável pediu popup e verificação mais rápida, e os artefatos foram revistos de cima para baixo:

- spec: US-6001, RF-6002 (2 s / toda abertura / 1 h na volta), RF-6015 (popup);
- clarify: C-6001 e C-6003 revistas, C-6010 nova;
- plan: ritmo, componente `UpdatePrompt`, Allowed Paths, Decision Log;
- tasks: T6012 (ritmo) e T6013 (popup) novas; T6010 depende delas; T6004 e T6007 continuam válidas e são ajustadas
  pelas novas, sem reabrir.

Sem contradição nova:

- Os números 2 s / 1 h / 30 s são iguais em RF-6002, C-6003 revista, plan e T6012.
- O popup não precisa de canal IPC: usa `installUpdateNow`/`openUpdateDownload` existentes, e a lembrança do "Depois"
  fica no renderer. O contrato não muda.
- `pages/**` continua proibido: o popup é renderizado pelo `AppInfoFooter`, já presente só nas telas certas.
- Os valores 10 s / 4 h citados abaixo valem só para a versão anterior desta análise.
- C-6011 e T6014 (UAC sem espera), achados no E2E: só `apps/desktop/package.json`, dentro do Scope Lock, sem RF novo
  nem dependência nova. Cobre RF-6006/RF-6007 na experiência real.
- C-6010 revista e T6015 (foco inicial em "Depois"): só o `UpdatePrompt`, sem impacto em contrato nem em outras
  tasks.

## 1. Inconsistências

Nenhuma pendente. Encontradas nesta revisão e corrigidas upstream antes do PASS:

- **RN-6001 e RF-6001 sem verificação:** os padrões do updater (sem downgrade, sem prerelease) não estavam nas tasks.
  Corrigido: a T6005 fixa `allowDowngrade = false` e `allowPrerelease = false`.
- **Mock do IPC nos testes de página:** um estado padrão diferente de `off` mudaria o rodapé nos testes de
  `pages/**`, que são Prohibited. Corrigido: a T6005 exige `mode: 'off'` no mock padrão.
- **Edge case do UAC recusado:** a spec dizia "próxima abertura", mas o intervalo de 4 h (C-6003) adiaria isso.
  Corrigido para "próxima verificação" (arquivo em cache).
- **Chave de build:** a ADR 0015 §5 citava `build.mlab.autoUpdate`, que o schema do `electron-builder` recusa.
  Corrigido na ADR (commit `83027c2`) e na C-6007.
- **Contrato/tipo:** a ADR dizia que `packages/types` não mudava, contra o precedente da 021. Corrigido na ADR (commit
  `184708b`) e na C-6002.

Conferências sem achado:

- A tabela de estados (spec §8), o contrato (`UpdateStatus`) e o plan §3 usam os mesmos estados: `idle`, `checking`,
  `downloading`, `ready`, `available`; `off` é modo, não estado.
- Os valores 10 s, 4 h e 30 s são iguais na spec (RF-6002), no clarify (C-6003), no plan e na T6004.
- As faixas `600x` (RF, RNF, RN, C, T) não colidem: fora da 060 só aparecem na ADR 0015, que cita a própria 060.
- Os testes de página que procuram `MLab v9.8.7` (`Dashboard.test.tsx:177`, `ProfessorEntry.test.tsx:63`) continuam
  válidos: o segmento de atualização é outro nó e não aparece com `mode: 'off'`.

## 2. Cobertura

| Requisito | Task |
|---|---|
| RF-6001 | T6005 (provider github, `allowPrerelease = false`), T6008 (só releases Latest recebem os yml) |
| RF-6002 | T6004 |
| RF-6003 | T6004, T6010 |
| RF-6004 | T6004, T6005 (`set-active-room`), T6010 |
| RF-6005 | T6004, T6010 |
| RF-6006 | T6006, T6007 (botão), T6010 |
| RF-6007 | T6006, T6010 |
| RF-6008 | T6004 (`releasePageUrl`, `openDownload`), T6007 (botão) |
| RF-6009 | T6003, T6004, T6007 |
| RF-6010 | T6004, T6007 |
| RF-6011 | T6010 |
| RF-6012 | T6008 |
| RF-6013 | T6002 (chave), T6004 (`off`), T6009 (passo do rebase) |
| RF-6014 | T6004 (estados), T6007 (rodapé) |
| RF-6015 | T6013 (popup), T6010 (E2E) |
| RF-6002 (revisto) | T6012 |
| RNF-6001 | T6005 (canais sem parâmetros), T6004 (URL no main) |
| RNF-6002 | T6002 (`verifyUpdateCodeSignature: false`), comportamento do updater (`sha512`) |
| RNF-6003 | T6004 (nada com sala), updater (`.blockmap`) |
| RNF-6004 | T6005, T6006 |
| RNF-6005 | T6002 |
| RNF-6006 | T6007 |
| RN-6001 | T6005 (`allowDowngrade = false`) |
| RN-6002 | T6003 |

## 3. Contratos sem consumidor/produtor

Nenhum.

- Cada canal de `ipc-update.md` tem produtor (T6005/T6006) e consumidor (T6007).
- `getUpdateState` e `onUpdateState` são usados por `useUpdateState`.
- `checkForUpdatesNow`, `setUpdateAutoCheck`, `installUpdateNow` e `openUpdateDownload` são usados pelo
  `AppInfoFooter`.
- O inventário da 003 é atualizado na T6001. Os tipos vêm de `packages/types`, como pede a Regra do inventário.

## 4. Tarefas fora do Scope Lock

Nenhuma.

- Todos os Allowed Paths das tasks estão nos Allowed Paths do plan.
- A T6011 só toca arquivos de versão via `npm run bump`.
- A T6010 só escreve no `converge.md`; o bump local da N+1 é descartado sem commit.
- Ruleset de tag e rebase da edição HTTPS estão em OUT e vão ao `converge.md` como passos do responsável.

## 5. Riscos de segurança/performance

- **Sem assinatura:** a confiança passa à conta e ao pipeline do GitHub. É um risco aceito na ADR 0015 §3, que depende
  do ruleset de tag `v*`, ainda inexistente (fora do código, registrar no converge).
- **UAC em todo update** (`perMachine`): aceito; a opção de desligar existe.
- **Instalação no encerramento:** o `install` roda depois de sala, overlay e backend encerrados (C-6005). O caminho
  do timeout de 8 s também instala, depois do `forceKillSync` do backend.
- **Primeira entrega:** a versão que traz o recurso não se atualiza sozinha para ela mesma. O primeiro update
  automático real é o da release seguinte, a ser conferido em campo (Windows).
- **macOS e AppImage:** o E2E local é Windows. As duas plataformas ficam cobertas por testes unitários e pelo CI;
  conferir na primeira release real e registrar no converge.

## 6. Duplicações ou conflitos

Nenhum.

- A instalação ao sair existe só no `shutdown()`: o `autoInstallOnAppQuit` do updater fica desligado.
- A URL do repositório vem só do `build.publish` (C-6008); não fica duplicada no código.

## 7. Resultado

- [ ] FAIL — corrigir upstream antes de implementar.
- [x] PASS — não foram encontrados bloqueadores. Próxima execução: T6001. Revalidado em 2026-12-14: próxima
  execução, T6012.
