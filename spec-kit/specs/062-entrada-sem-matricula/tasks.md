# Tasks: Entrada na Transmissão sem Matrícula

Feature: `062-entrada-sem-matricula`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados; ADR 0016 aprovada
Status: READY

Regras:
- testes da task verdes antes de marcar `[x]`;
- um commit atômico por task, com `Ref: T62xx` e `Refs #201`;
- branch `feat/entrada-sem-matricula`.

### T6201 — Contrato e tipos
[ ] T6201
Allowed Paths: `spec-kit/specs/001-screen-share-core/contracts/room-api.md`, `packages/types/src/index.ts`
Prohibited Paths: `apps/**`, `packages/ui/**`, `.github/**`
Checks:
- [ ] `room-api.md`: `student_id_required` no `info`; `student_id` opcional no `join` só com a opção liberada (RF-6203,
  RF-6204); rota `PUT /rooms/{roomId}/join-policy` com request, response e erros (RF-6202); tabela de autorização.
- [ ] `@mlab/types`: `RoomJoinPolicyRequest`/`RoomJoinPolicyResponse` e `RoomInfoResponse` com `student_id_required`.
- [ ] `npm run lint` verde.

### T6202 — Backend da sala: opção, rota, `info` e `join`
[ ] T6202
Depends On: T6201
Allowed Paths: `apps/backend/internal/room/handler.go`, `apps/backend/internal/room/model.go`,
`apps/backend/internal/room/store.go`, `apps/backend/internal/room/room_test.go`
Prohibited Paths: `apps/backend/internal/signaling/**`, `apps/backend/internal/ops/**`, `apps/backend/internal/auth/**`,
`apps/backend/cmd/**`, `apps/desktop/**`, `apps/web/**`
Checks:
- [ ] `Room.AllowWithoutStudentID`, `Store.SetJoinPolicy`, rota `PUT /rooms/{roomId}/join-policy` (RF-6201, RF-6202).
- [ ] Testes: casos da spec §8 (as duas tabelas), `info` reflete o valor, homônimos sem matrícula aceitos, matrícula
  conectada `409` com a opção liberada (RF-6208), claim `student_id` vazia.
- [ ] `go test ./...` em `apps/backend` verde (inclui `TestJoinValidation` existente).

### T6203 — Backend do painel: ban por IP e agrupamento por nome
[ ] T6203
Depends On: T6202
Allowed Paths: `apps/backend/internal/ops/service.go`, `apps/backend/internal/ops/export.go`,
`apps/backend/internal/ops/service_test.go`, `apps/backend/internal/signaling/hub_session_test.go`
Prohibited Paths: `apps/backend/internal/room/**`, `apps/backend/internal/signaling/*.go` exceto
`hub_session_test.go`, `apps/desktop/**`, `apps/web/**`
Checks:
- [ ] `kick` com `ban` de aluno sem matrícula bane o IP e registra detalhe `IP` (RF-6209).
- [ ] `buildPresence`/`buildStudentLog`: chave matrícula ou nome normalizado; eventos sem matrícula entram (RF-6210).
- [ ] Teste do hub: dois alunos sem matrícula com o mesmo nome ficam conectados juntos (RF-6208).
- [ ] `go test ./...` em `apps/backend` verde.

### T6204 — App do professor: switch no preparo
[ ] T6204
Depends On: T6202
Allowed Paths: `apps/desktop/src/renderer/services/room.ts`, `apps/desktop/src/renderer/services/room.test.ts`,
`apps/desktop/src/renderer/pages/Room.tsx`, `apps/desktop/src/renderer/pages/Room.test.tsx`
Prohibited Paths: `apps/desktop/src/main/**`, `apps/desktop/src/renderer/hooks/**`, `apps/desktop/src/renderer/App.tsx`,
`packages/ui/**`, `apps/web/**`, `apps/backend/**`
Checks:
- [ ] `setJoinPolicy(roomId, studentIdRequired)` chama o PUT com o token do professor.
- [ ] Switch logo abaixo do de gravação, mesmo componente, texto da RF-6205, desligado ao abrir; ligar chama o PUT;
  falha volta o switch; não aparece depois de iniciar a transmissão.
- [ ] Troca de `room.id` com a opção ligada reaplica o PUT (RF-6206).
- [ ] `npm --prefix apps/desktop run test` e `npm run lint` verdes.

### T6205 — App do professor: cards sem matrícula
[ ] T6205
Depends On: T6204
Allowed Paths: `apps/desktop/src/renderer/pages/Room.tsx`, `apps/desktop/src/renderer/pages/RoomHandRaise.test.tsx`
Prohibited Paths: `apps/desktop/src/main/**`, `apps/desktop/src/renderer/hooks/**`, `packages/ui/**`, `apps/web/**`,
`apps/backend/**`
Checks:
- [ ] Cards de mãos levantadas e de alunos presentes sem a linha "Matrícula" quando falta; com matrícula, igual (RF-6211).
- [ ] Teste com aluno sem matrícula: nenhum "Não informada"; chat e seletor privado sem `()`.
- [ ] `npm --prefix apps/desktop run test` verde.

### T6206 — Web: entrada com matrícula opcional
[ ] T6206
Depends On: T6202
Allowed Paths: `apps/web/src/services/api.ts`, `apps/web/src/pages/Join.tsx`, `apps/web/src/pages/Join.test.tsx`
Prohibited Paths: `apps/web/src/pages/Room.tsx`, `apps/web/src/App.tsx`, `apps/web/src/ops/**`, `packages/ui/**`,
`apps/desktop/**`, `apps/backend/**`
Checks:
- [ ] Comportamento da RF-6207: obrigatório sem `info`; opcional com `student_id_required: false`; formato validado se
  preenchido; envio de `student_id: ""`; `400` refaz o `info` e volta a exigir.
- [ ] Testes existentes do `Join.test.tsx` seguem verdes; `npm --prefix apps/web run test` e `npm run lint` verdes.

### T6207 — Painel de diagnóstico sem matrícula
[ ] T6207
Depends On: T6203
Allowed Paths: `apps/web/src/ops/RoomView.tsx`, `apps/web/src/ops/ops.test.tsx`
Prohibited Paths: `apps/web/src/pages/**`, `packages/ui/**`, `apps/desktop/**`, `apps/backend/**`
Checks:
- [ ] Linha da matrícula só com matrícula; confirmações sem `()`; "Remover e banir" sem matrícula cita o IP e a contagem
  (RF-6209, RF-6211).
- [ ] `studentLog` e filtro com chave matrícula ou nome (RF-6210).
- [ ] `npm --prefix apps/web run test` verde.

### T6208 — E2E: aluno entra só com o nome
[ ] T6208
Depends On: T6206
Allowed Paths: `apps/web/e2e/aluno.e2e.ts`, `apps/web/e2e/fixtures.ts`
Prohibited Paths: `apps/web/src/**`, `apps/desktop/**`, `apps/backend/**`, `packages/**`
Checks:
- [ ] Com a opção liberada pela API, o aluno entra só com o nome e chega à sala.
- [ ] Com a opção desligada, o envio sem matrícula é recusado.
- [ ] `npm --prefix apps/web run test:e2e` verde (ou impossibilidade registrada no converge).

### T6209 — Converge e versão
[ ] T6209
Depends On: T6201, T6202, T6203, T6204, T6205, T6206, T6207, T6208
Allowed Paths: `spec-kit/specs/062-entrada-sem-matricula/**`, `package.json`, `package-lock.json`,
`apps/*/package.json`, `packages/*/package.json`
Prohibited Paths: `apps/**/src/**`, `apps/backend/**/*.go`, `packages/*/src/**`, `.github/**`
Checks:
- [ ] `converge.md` com evidências por requisito, desvios e nível MINOR justificado.
- [ ] `npm run bump -- minor` e `npm run version:check`; commit `chore(release): versao X.Y.0`.
- [ ] `npm run spec:check` verde.
