# Tasks: Faixas UDP dos Testes da SFU

Feature: `067-faixas-udp-testes-sfu`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados
Status: READY

### T6701 — Faixas fora da faixa dinâmica e falha imediata sem candidato
[x] T6701
Allowed Paths: `apps/backend/internal/webrtc/{simulcast,conn_diag,room,sfu,sfu_security,stats}_test.go`,
`apps/backend/cmd/server/main_test.go`, `apps/backend/cmd/server/smoke_helpers_test.go`,
`spec-kit/specs/004-smoke-regression/plan.md`, `spec-kit/specs/004-smoke-regression/tasks.md`,
`spec-kit/specs/067-faixas-udp-testes-sfu/tasks.md`
Prohibited Paths: demais arquivos de `apps/**`, `packages/**`, `.github/**`, `go.mod`, `go.sum`
Checks:
- [x] Nenhuma faixa fixa de teste em 49152 ou acima, exceto o teste de carga (RF-6701).
- [x] `checkHostCandidates` com teste próprio, usado nos dois helpers de conexão (RF-6702).
- [x] `go vet` e `go test ./...` verdes; smoke verde; `-count=20` no teste da #209 sem falha (RNF-6701).

### T6702 — Converge
[ ] T6702
Depends On: T6701
Allowed Paths: `spec-kit/specs/067-faixas-udp-testes-sfu/**`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`, `spec-kit/docs/adrs/**`
Checks:
- [ ] `converge.md` com evidências, desvio registrado e impacto de versão.
- [ ] `npm run spec:check` com PASS.
