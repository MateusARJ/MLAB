# Clarify: Storage do jsdom nos Testes com Node 25+

Feature: `061-testes-storage-node-26`
Status: CLOSED

Decisões registradas em 2026-12-14, na correção da issue #188 pedida pelo responsável.

## C-6101 — Como corrigir

- **Opções:**
  - (A) `--no-experimental-webstorage` no `execArgv` do Vitest;
  - (B) fixar a faixa de Node em `engines`/`.nvmrc`;
  - (C) atualizar o Vitest;
  - (D) repor `localStorage`, `sessionStorage` e `Storage` do jsdom no `setup.ts` de cada app.
- **Resposta:** **D**.
  - (A) o Node 20 não reconhece a flag e recusa o processo; exigiria condicional e ainda dependeria do pool `forks`.
  - (B) contradiz `engines >=20` e o README ("Node.js 20+"), e não conserta nada.
  - (C) muda dependência para resolver um problema só do ambiente de teste.
  - (D) não depende de flag, pool nem versão do Node, e foi provada antes do plano com um setup temporário: web 116/116
    e desktop 543/543 com Node 26.
- **Impacto em spec:** RF-6101, RNF-6101.

## C-6102 — Entrega, faixa de IDs e versão

- **Entrega:** uma feature e um PR, branch `fix/testes-storage-node-26`, a partir da `main` e para a `main`
  (ADR 0011).
- **Faixa de IDs:** `US-610x`, `RF-610x`, `RNF-610x`, `C-610x` e `T610x` (busca sem resultado).
- **Impacto de versão:** **nenhum**. Só setup de teste, nada do instalador muda (`docs/versionamento.md` §2).

## Resultado

CLOSED: C-6101 e C-6102 respondidas, sem ambiguidade em aberto.
