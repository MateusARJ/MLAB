# Converge: Diagnóstico de Conexão nos Testes da SFU

Feature: `065-diagnostico-conexao-testes-sfu`
Status: DONE
Branch: `test/diagnostico-conexao-testes-sfu`, a partir da `main` @ `4030545` (2.8.0)

## 1. Evidências

Ambiente local: Windows 11, Go 1.27.5, Pion v3.3.0.

- `go vet ./internal/webrtc/`: limpo.
- `go test -count=1 ./internal/webrtc/`: `ok` (8,98 s), inclusive `TestDescribeConnection_ConexaoNova` e
  `TestWaitPCConnected_TimeoutTrazDescricao`.
- Exemplo da mensagem num timeout forçado de uma conexão que nunca negociou:
  `timeout (estado new); conexão=new ice=new coleta=new sinalização=stable; candidatos locais=[]; candidatos remotos=[]; pares=[]`.
- `go.mod` e `go.sum` intactos; `git status` só com `simulcast_test.go` e `conn_diag_test.go`.

## 2. Requisitos

| Requisito | Evidência |
|---|---|
| RF-6501 | `waitPCConnected` anexa `describeConnection(pc)` ao erro de timeout e ao de `failed`/`closed` (`simulcast_test.go`) |
| RF-6502 | `describeConnection` em `conn_diag_test.go`: estados, candidatos e pares, ordenados |
| RNF-6501 | limites de 10 s e asserções dos testes existentes inalterados; testes de simulcast verdes |
| RNF-6502 | nenhuma dependência nova |
| RNF-6503 | helper em arquivo `_test.go` |

## 3. Desvios registrados

- Nenhum novo. A #209 segue aberta (causa desconhecida).

## 4. Trabalho restante

- Na próxima falha de conexão em teste da SFU no CI, ler a descrição da mensagem e decidir entre ajustar o limite de tempo e
  investigar o par ICE (C-6501). Só então fechar a #209.
- Fora do escopo: reproduzir a falha, mudar timeouts ou o runner.

## 5. Impacto de versão

**Nenhum** (C-6502): só código de teste; nada do instalador muda (`docs/versionamento.md` §2).
