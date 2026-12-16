# Tasks: Diagnóstico de Conexão nos Testes da SFU

Feature: `065-diagnostico-conexao-testes-sfu`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados
Status: PENDING

Regras:
- `go vet ./internal/webrtc/` e `go test ./internal/webrtc/` verdes antes de marcar `[x]`;
- um commit atômico por task, com `Ref: T650x` e `Refs #209`;
- branch `test/diagnostico-conexao-testes-sfu`.

### T6501 — Helper de diagnóstico e uso em `waitPCConnected`
[ ] T6501
Allowed Paths: `apps/backend/internal/webrtc/conn_diag_test.go`, `apps/backend/internal/webrtc/simulcast_test.go`,
`spec-kit/specs/065-diagnostico-conexao-testes-sfu/tasks.md`
Prohibited Paths: `apps/backend/**` exceto os dois arquivos acima, `apps/desktop/**`, `apps/web/**`, `packages/**`,
`.github/**`, `go.mod`, `go.sum`
Checks:
- [ ] `describeConnection` com estados, candidatos e pares ordenados (RF-6502), em arquivo `_test.go` (RNF-6503).
- [ ] `waitPCConnected` anexa a descrição ao erro de timeout e ao de `failed`/`closed`; limites de tempo inalterados (RF-6501, RNF-6501).
- [ ] Teste do helper cobre uma conexão recém-criada e um timeout forçado.
- [ ] `go vet ./internal/webrtc/` e `go test -count=1 ./internal/webrtc/` verdes; `go.mod` e `go.sum` intactos (RNF-6502).

### T6502 — Converge
[ ] T6502
Depends On: T6501
Allowed Paths: `spec-kit/specs/065-diagnostico-conexao-testes-sfu/**`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`, `spec-kit/docs/adrs/**`
Checks:
- [ ] `converge.md` com evidências e impacto de versão (nenhum, C-6502).
- [ ] `npm run spec:check -- spec-kit/specs/065-diagnostico-conexao-testes-sfu` com PASS.
