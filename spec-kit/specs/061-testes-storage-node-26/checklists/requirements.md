# Checklist de Requisitos: Storage do jsdom nos Testes com Node 25+

Feature: `061-testes-storage-node-26`
Status: APPROVED

## Completude

- [x] Cada requisito (RF-6101, RF-6102, RNF-6101, RNF-6102) tem task.
- [x] Ambiguidades fechadas (C-6101 e C-6102).
- [x] Evidência registrada: 7 falhas no web e 3 no desktop com Node v26.15.0.

## Coerência

- [x] Os testes da 049 (web) e do kill-switch do cursor (desktop) continuam iguais (RF-6102).
- [x] Sem incremento de versão, coerente com `docs/versionamento.md` §2 (só teste).
- [x] IDs da faixa `610x` não colidem.

## Viabilidade

- [x] O Vitest 2.1.9 expõe `globalThis.jsdom`, e os três globais do Node 26 são `configurable`.

## Resultado

APPROVED
