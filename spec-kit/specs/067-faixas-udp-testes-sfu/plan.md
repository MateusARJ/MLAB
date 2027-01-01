# Plan: Faixas UDP dos Testes da SFU

Feature: `067-faixas-udp-testes-sfu`
Status: READY
Spec: `./spec.md`
Clarify: `./clarify.md` (C-6701 a C-6703)

## 1. Summary

Troca das constantes de porta nos testes e `checkHostCandidates(sdp)` em `conn_diag_test.go`, chamado por `publishTo` e
`connectTestSubscriber`.

## 2. Technical Context

| Item | Decisão | Ref |
|---|---|---|
| Faixas `internal/webrtc` | 20000–21160 | RF-6701 |
| Faixas `cmd/server` | smoke 22000–22100; demais 23000–23100 | RF-6701 |
| Falha imediata | `checkHostCandidates`, com teste próprio | RF-6702 |
| Teste de carga | segue na faixa de produção | spec §3 |

## 3. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| Outro programa usar parte da faixa nova | menos portas livres | o Pion tenta as 101 portas; sem nenhuma, a mensagem diz a causa |
| Faixa dinâmica do sistema alterada pelo administrador | volta a exposição | mensagem do RF-6702 traz o comando de conferência |

## Scope Lock

### IN

- Faixas UDP e checagem de candidato nos testes; referência às portas na 004.

### OUT

- Código de produção, faixa de produção, teste de carga, timeouts.

### Allowed Paths

- `apps/backend/internal/webrtc/{simulcast,conn_diag,room,sfu,sfu_security,stats}_test.go`
- `apps/backend/cmd/server/main_test.go`, `apps/backend/cmd/server/smoke_helpers_test.go`
- `spec-kit/specs/004-smoke-regression/plan.md`, `spec-kit/specs/004-smoke-regression/tasks.md` (só a faixa UDP)
- `spec-kit/specs/067-faixas-udp-testes-sfu/**`

### Prohibited Paths

- demais arquivos de `apps/**`, `packages/**`, `.github/**`, `docs/**`, `spec-kit/docs/adrs/**`, `go.mod`, `go.sum`

### Dependencies

- Nenhuma nova.

### Non-Goals

- Mudar o RNF-14; tratar SDP sem candidato em produção.

## 4. Constitution Check

- [x] Princípio I: spec READY, clarify CLOSED.
- [x] Princípios II, III e V: autorização, SFU de produção e contratos intocados.
- [x] Princípio IV: nenhuma meta de desempenho declarada.
- [x] Princípio VI: Scope Lock e paths por task.
- [x] Princípio VII: uma função de teste, com dois consumidores.
- [x] Princípios VIII e IX: converge na T6702; exposição da produção vira issue.

## 5. Decision Log

| Data | Decisão | Ref |
|---|---|---|
| 2027-01-01 | Faixas fora da faixa dinâmica, sem mudar timeout | C-6701 |
| 2027-01-01 | Produção fica para issue própria | C-6702 |
