# Spec: Faixas UDP dos Testes da SFU fora da Faixa Dinâmica

Status: READY
Feature ID: `067-faixas-udp-testes-sfu`
Origem: issue #209, diagnosticada depois da 065. Muda só código de teste do backend; não muda código de produção,
contrato nem ADR.

## 1. Objetivo

Os testes que sobem a SFU não falham mais porque o sistema operacional reservou as portas UDP que eles usam, e, se
nenhuma porta abrir, a falha diz isso na hora.

## 2. Contexto

- No run 49852890303 (tentativa 1, `Build windows`), o log da SFU traz `[Pion] ice aviso: Failed to listen udp` para os
  dois IPs do runner. No Pion (`listenUDPInPortRange`), esse aviso só sai depois de todas as portas da faixa
  (51060–51160) serem recusadas: a SFU ficou sem candidato ICE e o publisher parou em `connecting` até os 10 s.
- As faixas fixas dos testes (50000–53100) ficam na faixa dinâmica do Windows (49152–65535), onde o Hyper-V/WinNAT
  reserva blocos de 100 portas. Reprodução local em 2026-12-26: na faixa reservada 54209–54308, a abertura dá
  `AccessDenied` e a coleta termina com 0 candidatos; em 51060–51159, com 10.
- O log do CI não guarda o erro do socket: a reserva pelo Windows no runner é a causa provável, não comprovada.

## 3. Escopo

### Incluído

- Faixas UDP fixas dos testes de `internal/webrtc` e `cmd/server`; falha imediata sem candidato ICE.

### Não incluído

- Código e faixa de produção (RNF-14); teste de carga, que mede a faixa de produção; timeouts.

## 4. Atores

- **Mantenedor**: depende do CI verde e lê o log quando um teste falha.

## 5. User Stories

### US-6701 — CI sem falha por porta reservada

Como mantenedor, quero que os testes da SFU usem portas que o sistema não reserva, para o CI não falhar sem defeito.

- Dado um Windows com blocos reservados na faixa dinâmica, quando os testes rodam, então a SFU abre as suas portas.
- Dado que nenhuma porta da faixa abre, quando o teste negocia, então ele falha na hora e a mensagem aponta a causa.

## 6. Requisitos Funcionais

- RF-6701: as faixas UDP fixas dos testes ficam entre 20000 e 32000, sem sobreposição entre pacotes.
- RF-6702: os helpers de conexão dos testes de simulcast falham de imediato se o SDP da SFU não tiver candidato ICE.

## 7. Requisitos Não Funcionais

- RNF-6701 — comportamento: timeouts e asserções existentes não mudam.
- RNF-6702 — dependências: nenhuma nova; nada vai para o binário.

## 8. Estados e Erros

| Situação | Resultado |
|---|---|
| SDP da SFU com candidato | o teste segue como hoje |
| SDP da SFU sem candidato | falha imediata, com a causa e o comando de conferência no Windows |

## 9. Dados/Contratos impactados

- Nenhum.

## 10. Critérios de Sucesso

- `go test ./...` verde; 20 repetições do teste da #209 sem falha; builds de Windows, Linux e macOS verdes no PR.
