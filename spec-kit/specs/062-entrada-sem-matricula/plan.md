# Plan: Entrada na Transmissão sem Matrícula

Feature: `062-entrada-sem-matricula`
Status: READY
Spec: `./spec.md`
Clarify: `./clarify.md` (C-6201 a C-6209)
ADR: `spec-kit/docs/adrs/0016-entrada-sem-matricula.md` (APROVADA)

## 1. Summary

```text
Dashboard cria a sala (matrícula exigida, padrão)
  -> preparo: switch "Permitir entrada sem matrícula" -> PUT /rooms/{id}/join-policy (dono)
  -> GET /info devolve student_id_required -> Join.tsx mostra "Matrícula (opcional)"
  -> POST /join aceita student_id vazio só com a opção liberada
  -> hub: sem matrícula = sem sessão única; painel: ban por IP; presença/log por nome
```

1. Contrato e tipos (T6201).
2. Backend da sala: campo, rota, `info` e `join` (T6202).
3. Backend do painel: ban por IP e agrupamento por nome (T6203).
4. App do professor: switch e reaplicação (T6204); cards sem "Não informada" (T6205).
5. Web: formulário (T6206); painel (T6207); E2E (T6208).
6. Converge e versão MINOR (T6209).

## 2. Technical Context

| Item | Decisão | Ref |
|---|---|---|
| Estado | `Room.AllowWithoutStudentID bool` em memória; zero exige matrícula | RF-6201, RNF-6204, C-6206 |
| Store | `SetJoinPolicy(ctx, roomID, allow bool) error` na interface `Store` e no `inMemoryStore`; `ErrRoomNotFound`/`ErrRoomClosed` | RF-6202 |
| Rota | `PUT /rooms/{roomId}/join-policy` em `RegisterProtectedRoutes`; papel e dono como `getLink`; body com ponteiro `*bool` para exigir o campo | RF-6202 |
| `join` | regra de obrigatoriedade lida da sala encontrada; a busca da sala passa para antes da validação da matrícula | RF-6203, RF-6204 |
| Sessão única | sem mudança de código no hub (`studentKey` já devolve `""`); testes confirmam | RF-6208 |
| Ban | `ops/service.go` `kick` com `ban`: matrícula vazia -> `Ban(rm.ID, "", p.IP)`; auditoria detalhe `"IP"` | RF-6209 |
| Presença | chave `matrícula` ou `nome:` + nome normalizado em `buildPresence`/`buildStudentLog`; idem `studentLog` no painel | RF-6210 |
| Desktop | `setJoinPolicy` em `services/room.ts`; estado `allowWithoutStudentId` + `sessionStarted` em `Room.tsx`; efeito em `[room.id, allowWithoutStudentId]` aplica a opção (cobre a recriação do 053 sem mexer no hook) | RF-6205, RF-6206 |
| Web | `RoomInfo.student_id_required` opcional no tipo; ausente = exigida | RF-6207 |
| Versão | MINOR | C-6209 |

## 3. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| Mover a busca da sala antes da validação muda a ordem dos erros (`404` antes de `400`) | testes existentes esperam `400` sem sala | validar nome vazio antes; validar formato da matrícula preenchida antes; só a obrigatoriedade depende da sala; rodar `TestJoinValidation` |
| Efeito do desktop chamar o PUT ao abrir a sala com `false` | chamada extra | aplicar só quando o valor for `true` ou quando mudar depois de aplicado; teste cobre |
| Página do aluno desatualizada | `400` inesperado | RF-6207 refaz o `info` |
| Ban por IP atinge outros alunos | remoção em massa | confirmação com contagem (RF-6209) |

## Scope Lock

### IN

- opção de entrada sem matrícula por sala (backend, rota, `info`, `join`);
- switch no preparo e reaplicação após recriação da sala;
- formulário do aluno com matrícula opcional;
- ban por IP, presença e log por nome para aluno sem matrícula;
- renderização condicional da matrícula no desktop e no painel;
- testes, contrato, tipos, E2E, converge e versão.

### OUT

- mudar a opção com a transmissão em andamento; switch na tela ao vivo;
- histórico do chat privado (#184);
- persistência da opção entre salas ou execuções;
- qualquer mudança na SFU, no WebRTC ou na sinalização além de testes.

### Allowed Paths

- `packages/types/src/index.ts`
- `spec-kit/specs/001-screen-share-core/contracts/room-api.md`
- `spec-kit/specs/062-entrada-sem-matricula/**`
- `apps/backend/internal/room/handler.go`, `model.go`, `store.go`, `room_test.go`
- `apps/backend/internal/ops/service.go`, `export.go`, `service_test.go`
- `apps/backend/internal/signaling/hub_session_test.go` (só teste)
- `apps/backend/internal/signaling/moderation.go`, `hub_moderation_test.go` (silêncio sem matrícula, T6210)
- `apps/desktop/src/renderer/services/room.ts`, `room.test.ts`
- `apps/desktop/src/renderer/pages/Room.tsx`, `Room.test.tsx`, `RoomHandRaise.test.tsx`
- `apps/web/src/services/api.ts`
- `apps/web/src/pages/Join.tsx`, `Join.test.tsx`
- `apps/web/src/ops/RoomView.tsx`, `ops.test.tsx`
- `apps/web/e2e/aluno.e2e.ts`, `apps/web/e2e/fixtures.ts`
- `package.json`, `package-lock.json`, `apps/*/package.json`, `packages/*/package.json` (somente pelo `npm run bump`)

### Prohibited Paths

- `apps/backend/internal/webrtc/**`, `apps/backend/internal/auth/**`, `apps/backend/cmd/**`
- `apps/backend/internal/signaling/*.go` exceto `hub_session_test.go`, `moderation.go` e `hub_moderation_test.go`
- `apps/desktop/src/main/**`, `apps/desktop/src/renderer/hooks/**`, `apps/desktop/src/renderer/App.tsx`
- `apps/web/src/pages/Room.tsx`, `apps/web/src/App.tsx`
- `packages/ui/**`, `.github/**`, `spec-kit/docs/adrs/**` (já atualizadas antes das tasks)

### Dependencies

- Nenhuma nova (stdlib Go, React, Vitest e Playwright já usados).

### Non-Goals

- identificar convidados por outro dado (e-mail, código, cadastro);
- evitar homônimos sem matrícula;
- mudar estilos, cores, componentes ou layout.

## 4. Constitution Check

- [x] Princípio I: spec READY, clarify CLOSED, ADR 0016 aprovada.
- [x] Princípio II: obrigatoriedade decidida no servidor (RNF-6202); rota nova só para o dono.
- [x] Princípio III: SFU intocada.
- [x] Princípio IV: nenhuma meta de desempenho declarada.
- [x] Princípio V: contrato e tipos atualizados na T6201, antes do código.
- [x] Princípio VI: Scope Lock e paths por task.
- [x] Princípio VII: sem persistência nova (ADR 0005).
- [x] Princípio VIII: converge ao final (T6209).

## 5. Decision Log

| Data | Decisão | Ref |
|---|---|---|
| 2026-12-15 | Opção vale ao mudar, só no preparo | C-6201 |
| 2026-12-15 | Campo opcional, não escondido | C-6202 |
| 2026-12-15 | Homônimos sem matrícula permitidos | C-6203 |
| 2026-12-15 | Ban por IP sem matrícula | C-6204 |
| 2026-12-15 | Presença por nome sem matrícula | C-6205 |
| 2026-12-15 | Rota `PUT join-policy`; `info.student_id_required` | C-6206 |
| 2026-12-15 | MINOR | C-6209 |
| 2026-12-15 | Congelamento da opção só na interface | C-6210 |
| 2026-12-15 | Silêncio sem matrícula pelo participante; `moderation.go` entra no escopo (T6210) | C-6211 |
| 2026-12-15 | `services/room.test.ts` incluído nos paths para testar o PUT do `setJoinPolicy` (check da T6204) | T6204 |
