# Clarify: Diagnóstico de Conexão nos Testes da SFU

Feature: `065-diagnostico-conexao-testes-sfu`
Status: CLOSED

Decisões registradas em 2026-12-16, na investigação da #209 pedida pelo responsável.

## C-6501 — Diagnosticar, aumentar o timeout ou aguardar

- **Opções:** (A) imprimir diagnóstico no teste; (B) subir o timeout de 10 s para 30 s; (C) só registrar.
- **Resposta:** **A**, escolhida pelo responsável. A falha não foi reproduzida nem com CPU saturada, então não há evidência
  de que a causa seja lentidão (B poderia esconder um par ICE ruim); C deixa a próxima falha sem diagnóstico.
- **Impacto em spec:** RF-6501, RF-6502, RNF-6501.

## C-6502 — Entrega, faixa de IDs e versão

- **Entrega:** uma feature e um PR, branch `test/diagnostico-conexao-testes-sfu`, da `main` para a `main` (ADR 0011).
- **Faixa de IDs:** `US-650x`, `RF-650x`, `RNF-650x`, `C-650x`, `T650x` (a 064 fica reservada para a feature de qualidade do
  simulcast).
- **Issue:** a #209 continua aberta depois do PR (`Refs #209`, sem `Closes`): a causa segue desconhecida.
- **Impacto de versão:** **nenhum** (só `_test.go`; `docs/versionamento.md` §2).

## Resultado

CLOSED: C-6501 e C-6502 respondidas, sem ambiguidade em aberto.
