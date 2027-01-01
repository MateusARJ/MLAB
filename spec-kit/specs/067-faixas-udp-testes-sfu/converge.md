# Converge: Faixas UDP dos Testes da SFU

Feature: `067-faixas-udp-testes-sfu`
Status: DONE
Branch: `test/faixas-udp-testes-sfu`, a partir da `main` @ `898e778` (2.8.0)

## 1. Evidências

Ambiente local: Windows 11, 2027-01-01.

- `go vet` de `internal/webrtc` e `cmd/server` (também com a tag `smoke`): limpo.
- `go test -count=1` em todos os pacotes do backend: verde.
- `go test -tags smoke -run TestSmoke ./cmd/server`: verde.
- `TestSimulcast_AlunoRecebeUmaCamadaETrocaSemSalto` com `-count=20`: sem falha. Como a falha é rara (cerca de 1% no CI),
  a repetição só mostra que nada quebrou; a correção se apoia na causa (spec §2).

## 2. Requisitos

| Requisito | Evidência |
|---|---|
| RF-6701 | faixas entre 20000 e 23100; só o teste de carga usa a faixa de produção |
| RF-6702 | `checkHostCandidates` e `TestCheckHostCandidates`; usado em `publishTo` e `connectTestSubscriber` |
| RNF-6701 | timeouts e asserções sem mudança |
| RNF-6702 | só arquivos `_test.go`; `go.mod` e `go.sum` intactos |

## 3. Desvios registrados

- #215 (não bloqueante): a SFU devolve SDP sem candidato como sucesso, e a faixa de produção tem a mesma exposição.

## 4. Trabalho restante

- Nenhum na feature. Os builds de Windows, Linux e macOS são conferidos no PR.

## 5. Impacto de versão

**Nenhum** (C-6703): só teste e documentação.
