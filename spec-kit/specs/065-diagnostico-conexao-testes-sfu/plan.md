# Plan: Diagnóstico de Conexão nos Testes da SFU

Feature: `065-diagnostico-conexao-testes-sfu`
Status: READY
Spec: `./spec.md`
Clarify: `./clarify.md` (C-6501 e C-6502)

## 1. Summary

Novo arquivo `apps/backend/internal/webrtc/conn_diag_test.go` com `describeConnection(pc *webrtc.PeerConnection) string`:
estados (`ConnectionState`, `ICEConnectionState`, `ICEGatheringState`, `SignalingState`) e, de `pc.GetStats()`, os
`ICECandidateStats` (locais e remotos: tipo, IP, porta, protocolo) e os `ICECandidatePairStats` (estado, nomeado,
candidatos), ordenados. `waitPCConnected` em `simulcast_test.go` anexa a descrição aos seus erros. Teste próprio do
helper com uma `PeerConnection` recém-criada.

## 2. Technical Context

| Item | Decisão | Ref |
|---|---|---|
| Onde | helper em arquivo `_test.go` novo; uso em `waitPCConnected` | RF-6501, RNF-6503 |
| Fonte dos dados | API pública de `GetStats()` do Pion v3.3.0 (já em `go.mod`) | RF-6502, RNF-6502 |
| Timeout | inalterado (10 s) | RNF-6501, C-6501 |
| Versão | nenhuma | C-6502 |

## 3. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| `GetStats()` bloquear ou demorar numa conexão travada | o teste demora mais para falhar | só é chamado depois do timeout; o helper roda uma vez |
| Ordem instável do mapa de stats | log difícil de comparar | ordenar candidatos e pares |
| Descrição vaza dados sensíveis | exposição de IP no log do CI | só IPs de teste do runner, em log de CI de teste |

## Scope Lock

### IN

- Helper e teste do helper; uso em `waitPCConnected`.

### OUT

- Código de produção; timeouts; outros testes; correção da causa da #209.

### Allowed Paths

- `apps/backend/internal/webrtc/conn_diag_test.go`
- `apps/backend/internal/webrtc/simulcast_test.go` (só `waitPCConnected`)
- `spec-kit/specs/065-diagnostico-conexao-testes-sfu/**`

### Prohibited Paths

- `apps/backend/**` exceto os dois arquivos acima, `apps/desktop/**`, `apps/web/**`, `packages/**`, `.github/**`,
  `spec-kit/docs/adrs/**`, `docs/**`, `package.json`, `package-lock.json`, `apps/backend/go.mod`, `apps/backend/go.sum`

### Dependencies

- Nenhuma nova (Pion v3.3.0 já presente).

### Non-Goals

- Aumentar timeouts; reproduzir a falha da #209; mudar o runner.

## 4. Constitution Check

- [x] Princípio I: spec READY, clarify CLOSED.
- [x] Princípio II: nenhuma regra de autorização muda.
- [x] Princípio III: SFU de produção intocada.
- [x] Princípio IV: nenhuma meta de desempenho declarada.
- [x] Princípio V: nenhum contrato muda.
- [x] Princípio VI: Scope Lock e paths por task.
- [x] Princípio VII: mudança restrita a código de teste.
- [x] Princípio VIII: converge ao final (T6502).

## 5. Decision Log

| Data | Decisão | Ref |
|---|---|---|
| 2026-12-16 | Diagnóstico no teste, sem mudar timeout | C-6501 |
| 2026-12-16 | Branch e PR da/para a `main`; IDs `650x`; sem incremento; #209 segue aberta | C-6502 |
