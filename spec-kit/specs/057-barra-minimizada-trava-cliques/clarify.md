# Clarify: Cliques Travados depois de Minimizar a Barra Flutuante

Feature: `057-barra-minimizada-trava-cliques`
Status: CLOSED

Decisões registradas em 2026-12-04, no plano aprovado pelo responsável.

## C-5701 — Onde corrigir

- **Opções:** (A) no main, forçar click-through ao minimizar; (B) no renderer do overlay, calcular o hover pela
  posição do ponteiro além do enter/leave do React.
- **Resposta:** **B**. O main não sabe onde está a barra no Windows (o retângulo só é usado no Linux) e forçar o
  click-through quebraria o caso em que a barra abre sob o ponteiro. No renderer a causa (hover preso) é corrigida
  onde nasce, e serve ao Windows e ao Linux.
- **Impacto em spec:** RF-5701, RF-5702.

## C-5702 — Entrega, faixa de IDs e versão

- **Entrega:** uma feature e um PR para a `main`, branch `fix/barra-minimizada-trava-cliques` (ADR 0011).
- **Faixa de IDs:** `US-570x`, `RF-570x`, `RNF-570x`, `C-570x` e `T570x` (busca por `RF-57`, `C-57`, `T57` sem
  resultado).
- **Impacto de versão:** **PATCH**: correção sem capacidade nova nem contrato. 2.3.3 → 2.3.4.

## Resultado

CLOSED: C-5701 e C-5702 respondidas, sem ambiguidade em aberto.
