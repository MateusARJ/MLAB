# Tasks: Histórico do Chat Privado e Contador de Não Lidas

Feature: `066-historico-chat-privado`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados
Status: DONE

Regras:
- checks da task verdes antes de marcar `[x]`;
- um commit atômico por task, com `Ref: T660x` e `Refs #184`;
- branch `feat/historico-chat-privado`.

### T6601 — Contrato e tipos
[x] T6601
Allowed Paths: `spec-kit/specs/003-classroom-interaction/contracts/signaling-classroom.md`, `packages/types/src/index.ts`,
`spec-kit/specs/066-historico-chat-privado/tasks.md`
Prohibited Paths: `apps/**`, `packages/ui/**`, `.github/**`
Checks:
- [x] Contrato: `private-chat-history` com payload, destinatários e limite; `chat-history` sem mudança (RF-6604).
- [x] `@mlab/types`: tipo do evento e `PrivateChatHistoryPayload`.
- [x] `npm run lint` verde.

### T6602 — Backend: histórico privado no hub
[x] T6602
Depends On: T6601
Allowed Paths: `apps/backend/internal/signaling/hub.go`, `apps/backend/internal/signaling/message.go`,
`apps/backend/internal/signaling/private_history.go`, `apps/backend/internal/signaling/hub_private_history_test.go`,
`spec-kit/specs/066-historico-chat-privado/tasks.md`
Prohibited Paths: `apps/backend/internal/signaling/moderation.go`, `apps/backend/internal/webrtc/**`,
`apps/backend/internal/room/**`, `apps/backend/internal/auth/**`, `apps/backend/internal/ops/**`, `apps/web/**`,
`apps/desktop/**`
Checks:
- [x] Testes dos casos da spec §9 e de RF-6601 a RF-6605 e RF-6610.
- [x] Isolamento: outro aluno, e novo `join` com a mesma matrícula, não recebem a conversa (RN-6601).
- [x] `Snapshot` e `DeleteMessage` não alcançam privadas (RN-6602).
- [x] `go vet ./...` e `go test ./...` verdes.

### T6603 — Web: união do histórico e contador
[x] T6603
Depends On: T6602
Allowed Paths: `apps/web/src/hooks/useWebRTCSubscriber.ts`, `apps/web/src/hooks/useWebRTCSubscriber.test.ts`,
`apps/web/src/hooks/chatHistory.ts`, `apps/web/src/hooks/chatHistory.test.ts`, `apps/web/src/pages/Room.tsx`,
`apps/web/src/pages/Room.test.tsx`, `spec-kit/specs/066-historico-chat-privado/tasks.md`
Prohibited Paths: `apps/web/src/App.tsx`, `apps/web/src/ops/**`, `apps/desktop/**`, `apps/backend/**`, `packages/**`
Checks:
- [x] `chat-history` não apaga privadas; `private-chat-history` não duplica (RF-6606).
- [x] Contador: própria não conta; recebida conta; abrir zera; primeiro histórico não conta; queda conta (RF-6607 a
  RF-6609).
- [x] Testes do web e `npm run lint` verdes.

### T6604 — Desktop: união do histórico e contador
[x] T6604
Depends On: T6602
Allowed Paths: `apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`,
`apps/desktop/src/renderer/hooks/useWebRTCPublisher.test.ts`, `apps/desktop/src/renderer/hooks/chatHistory.ts`,
`apps/desktop/src/renderer/hooks/chatHistory.test.ts`, `apps/desktop/src/renderer/pages/Room.tsx`,
`apps/desktop/src/renderer/pages/Room.test.tsx`, `spec-kit/specs/066-historico-chat-privado/tasks.md`
Prohibited Paths: `apps/desktop/src/main/**`, `apps/desktop/src/renderer/App.tsx`, `apps/web/**`, `apps/backend/**`,
`packages/**`
Checks:
- [x] Mesmos casos da T6603, com as mensagens dos alunos como recebidas (RF-6606 a RF-6609).
- [x] Testes do desktop e `npm run lint` verdes.

### T6605 — Converge e versão
[x] T6605
Depends On: T6601, T6602, T6603, T6604
Allowed Paths: `spec-kit/specs/066-historico-chat-privado/**`, `package.json`, `package-lock.json`,
`apps/*/package.json`, `packages/*/package.json`
Prohibited Paths: `apps/**/src/**`, `apps/backend/**/*.go`, `packages/*/src/**`, `.github/**`
Checks:
- [x] Teste manual com um professor e dois alunos (desktop e celular), ou impossibilidade registrada (converge §4).
- [x] `converge.md` com evidências por requisito, desvios e nível MINOR.
- [x] `npm run bump -- minor`, `npm run version:check` e `npm run spec:check` verdes.
