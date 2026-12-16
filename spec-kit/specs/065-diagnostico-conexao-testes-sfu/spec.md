# Spec: Diagnóstico de Conexão nos Testes da SFU

Status: READY
Feature ID: `065-diagnostico-conexao-testes-sfu`
Origem: issue #209, desvio registrado na feature 063. Muda só código de teste do backend; não muda código de produção,
contrato nem ADR.

## 1. Objetivo

Quando um teste da SFU esgota o tempo esperando uma `PeerConnection` conectar, a mensagem de falha traz o estado
ICE e os candidatos, para que a próxima ocorrência da falha intermitente da #209 seja explicável.

## 2. Contexto

Verificado em 2026-12-16 na `main` @ `4030545`:

- Run 49852890303 (job `Build windows`, PR #208): `TestSimulcast_AlunoRecebeUmaCamadaETrocaSemSalto` falhou com
  `simulcast_test.go:398: publisher sem conexão: timeout (estado connecting)` após 10,06 s, com avisos
  `the DTLS transport has not started yet`. O mesmo código passou nos outros jobs do PR e na nova tentativa.
- A mensagem só traz o estado da conexão; não diz se o ICE chegou a formar um par, quais candidatos existiam nem se a
  coleta terminou.
- Não reproduzido: 30 de 30 execuções do teste no Windows local e 25 de 25 com a CPU saturada. Só 2 de 100 execuções
  do `build-all.yml` precisaram de nova tentativa.
- `waitPCConnected` (`apps/backend/internal/webrtc/simulcast_test.go:172`) é usado pelo publisher e pelo aluno de teste.

## 3. Escopo

### Incluído

- Helper de teste que descreve o estado de uma `PeerConnection` e seu uso na mensagem de timeout/falha de
  `waitPCConnected`.

### Não incluído

- Código de produção; timeouts (continuam 10 s); outros testes; correção da causa da #209.

## 4. Atores

- **Mantenedor**: lê o log do CI quando o teste falha.

## 5. User Stories

### US-6501 — Falha explicável

Como mantenedor, quero que a falha de conexão de um teste da SFU mostre o estado ICE e os candidatos, para identificar a
causa sem precisar reproduzir.

- Dado um teste cuja `PeerConnection` não conecta no tempo, quando ele falha, então a mensagem traz estado da conexão,
  estado ICE, estado da coleta, candidatos locais e remotos e os pares com estado e "nomeado".
- Dado um teste que conecta, então nada muda no comportamento nem no tempo.

## 6. Requisitos Funcionais

- RF-6501: `waitPCConnected` inclui, no erro de timeout e no de estado `failed`/`closed`, a descrição da conexão.
- RF-6502: a descrição tem estado da conexão, estado ICE, estado da coleta, estado de sinalização, candidatos
  (tipo, IP, porta, protocolo; locais e remotos) e pares (estado, nomeado, locais e remotos), em ordem estável.

## 7. Requisitos Não Funcionais

- RNF-6501 — comportamento: os limites de tempo e as asserções dos testes existentes não mudam.
- RNF-6502 — dependências: nenhuma nova.
- RNF-6503 — segurança: o helper só existe em arquivo `_test.go`; nada vai para o binário.

## 8. Estados e Erros

| Situação | Resultado |
|---|---|
| conectou dentro do prazo | `nil`, sem descrição |
| timeout | erro com `timeout (estado X)` e a descrição |
| estado `failed`/`closed` | erro com `estado X` e a descrição |
| sem estatísticas disponíveis | a descrição traz só os estados |

## 9. Dados/Contratos impactados

- Nenhum.

## 10. Critérios de Sucesso

- `go test ./internal/webrtc/` verde; o helper tem teste próprio; a mensagem de um timeout forçado mostra os campos do RF-6502.
