# Checklist de Requisitos: Histórico do Chat Privado e Contador de Não Lidas

Feature: `066-historico-chat-privado`
Status: APPROVED

## Completude

- [x] Cada requisito tem task (ver `analyze.md` §2).
- [x] Ambiguidades fechadas (C-6601 a C-6605).
- [x] Evidência do estado atual registrada (spec §2) e casos listados (spec §9).

## Coerência

- [x] Emendas em 003 (US-13, US-15, RN-304), nota em 058, ADR 0016 §8 e espelho RF009.
- [x] Divergências com a issue #184 registradas em C-6601 e C-6603.
- [x] Contrato e tipos na T6601, antes do código.
- [x] IDs da faixa `66xx` não colidem.

## Segurança

- [x] Seleção do histórico no servidor, pelo token (RNF-6601).
- [x] Mesma matrícula num novo `join` não abre a conversa (RN-6601).
- [x] Painel sem acesso às privadas (RN-6602).

## Resultado

APPROVED
