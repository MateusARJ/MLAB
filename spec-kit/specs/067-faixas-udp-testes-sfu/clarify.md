# Clarify: Faixas UDP dos Testes da SFU

Feature: `067-faixas-udp-testes-sfu`
Status: CLOSED

Decisões do plano aprovado pelo responsável em 2027-01-01.

## C-6701 — Como corrigir

- **Opções:** (A) mudar as faixas para fora da faixa dinâmica; (B) subir o timeout; (C) repetir o teste.
- **Resposta:** **A**. A SFU fica sem candidato ICE, então esperar mais não conecta (B), e a reserva vale enquanto o
  sistema estiver ligado, então repetir também falha (C).
- **Faixas:** cada porta atual menos 30000 (50000 → 20000, 52000 → 22000, 53000 → 23000). Ficam abaixo da faixa dinâmica
  do Windows (49152) e da do Linux (32768).

## C-6702 — Faixa de produção

- **Resposta:** não muda aqui. A 50000–50100 tem a mesma exposição, mas é fixada pelo RNF-14 e aparece no firewall dos
  usuários. Vira issue própria (`AGENTS.md` §14).

## C-6703 — Entrega, IDs e versão

- **Entrega:** um PR, branch `test/faixas-udp-testes-sfu`, da `main` para a `main` (ADR 0011). Fecha a #209.
- **IDs:** `670x`. A 064 está reservada para a qualidade do simulcast e a 066 é o histórico do chat privado.
- **Impacto de versão:** **nenhum** (só `_test.go` e documentação).

## Resultado

CLOSED: sem ambiguidade em aberto.
