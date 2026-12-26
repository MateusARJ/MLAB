# Plan: Histórico do Chat Privado e Contador de Não Lidas

Feature: `066-historico-chat-privado`
Status: READY
Spec: `./spec.md`
Clarify: `./clarify.md` (C-6601 a C-6605)

## 1. Summary

```text
chat-message privado -> hub guarda em privateHistory[participant_id do aluno] -> entrega como hoje
registro do cliente  -> chat-history (públicas) -> private-chat-history (aluno: a dele; professor: todas)
cliente              -> une por message_id -> contador = recebidas, não lidas, fora do primeiro histórico
```

## 2. Technical Context

| Item | Decisão | Ref |
|---|---|---|
| Estado | `privateHistory map[string][]privateEntry` no `Hub`, só na goroutine `run()`; `privateEntry` = mensagem + número de sequência, porque `sent_at` só tem segundos | RF-6601, RF-6604 |
| Separação | mapa próprio, fora de `chatHistory`: `Snapshot` e `DeleteMessage` do painel continuam só com públicas | RN-6602 |
| Código | arquivo novo `private_history.go`; `hub.go` só chama os ganchos | — |
| Fixação | `onPinMessage` atualiza a cópia; o corte pelo limite remove o ID de `pinnedPrivate` | RF-6605 |
| Liberação | `release()` descarta o mapa | RF-6610 |
| União | função pura em cada app (`chatHistory.ts`), usada pelo hook; marca `from_history` só no primeiro carregamento | RF-6606, RF-6609 |
| Contador | a página guarda as recebidas já lidas e zera quando a aba privada está visível | RF-6607, RF-6608 |
| Versão | MINOR | C-6605 |

## 3. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| Vazamento entre alunos | grave | chave pelo token; testes de isolamento, inclusive com a mesma matrícula num novo `join` |
| Histórico grande para o professor | mensagem longa no WebSocket ao reconectar | limite de 200 por conversa; teste com 50 conversas cheias registra o tamanho |
| `chat-history` apagar as privadas | conversa some na reconexão | RF-6606, com teste nos dois hooks |
| Contador geral subir com o histórico | badge falso no celular | RF-6609, com teste |

## Scope Lock

### IN

- histórico privado em memória, entrega e fixação;
- união dos históricos e contador da aba privada no web e no desktop;
- contrato, tipos, emendas de documentação, testes, converge e versão.

### OUT

- restaurar a sala após recarregar o app do professor;
- desligar o chat público (#181);
- painel de diagnóstico, SFU e WebRTC;
- contador por aluno.

### Allowed Paths

- `packages/types/src/index.ts`
- `spec-kit/specs/003-classroom-interaction/spec.md`, `spec-kit/specs/003-classroom-interaction/contracts/signaling-classroom.md`
- `spec-kit/specs/058-painel-de-diagnostico/spec.md` (só nota)
- `spec-kit/docs/adrs/0016-entrada-sem-matricula.md` (só nota no §8)
- `docs/requirements/functionals/RF009-*.md`
- `spec-kit/specs/066-historico-chat-privado/**`
- `apps/backend/internal/signaling/hub.go`, `message.go`, `private_history.go`, `hub_private_history_test.go`
- `apps/web/src/hooks/useWebRTCSubscriber.ts`, `useWebRTCSubscriber.test.ts`, `chatHistory.ts`, `chatHistory.test.ts`
- `apps/web/src/pages/Room.tsx`, `Room.test.tsx`
- `apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`, `useWebRTCPublisher.test.ts`, `chatHistory.ts`, `chatHistory.test.ts`
- `apps/desktop/src/renderer/pages/Room.tsx`, `Room.test.tsx`
- `package.json`, `package-lock.json`, `apps/*/package.json`, `packages/*/package.json` (somente pelo `npm run bump`)

### Prohibited Paths

- `apps/backend/internal/{webrtc,room,auth,ops}/**`, `apps/backend/cmd/**`
- `apps/backend/internal/signaling/moderation.go`
- `apps/desktop/src/main/**`, `apps/desktop/src/renderer/App.tsx`, `apps/web/src/App.tsx`, `apps/web/src/ops/**`
- `packages/ui/**`, `.github/**`

### Dependencies

- Nenhuma nova.

### Non-Goals

- persistência em disco; recuperação da conversa num novo `join`; mudança visual.

## 4. Constitution Check

- [x] Princípio I: spec READY e clarify CLOSED.
- [x] Princípio II: isolamento decidido no servidor e coberto por teste.
- [x] Princípio III: SFU intocada.
- [x] Princípio IV: nenhuma meta de desempenho declarada.
- [x] Princípio V: contrato e tipos na T6601, antes do código.
- [x] Princípio VI: Scope Lock e paths por task.
- [x] Princípio VII: sem persistência nem abstração nova.
- [x] Princípio VIII: converge na T6605.

## 5. Decision Log

| Data | Decisão | Ref |
|---|---|---|
| 2026-12-26 | Conversa do participante, não da matrícula | C-6601 |
| 2026-12-26 | Evento novo `private-chat-history` | C-6602 |
| 2026-12-26 | Recarga da janela do professor fora do escopo | C-6603 |
