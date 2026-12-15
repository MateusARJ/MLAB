# Plan: Storage do jsdom nos Testes com Node 25+

Feature: `061-testes-storage-node-26`
Status: READY
Spec: `./spec.md`
Clarify: `./clarify.md` (C-6101 e C-6102)

## 1. Summary

Nos dois `setup.ts`, logo depois dos imports, um bloco com comentário:

1. lê `globalThis.jsdom?.window` (o Vitest expõe a instância do JSDOM em `globalThis.jsdom`);
2. se existir, faz `Object.defineProperty(globalThis, key, { configurable: true, writable: true, value })` para
   `localStorage`, `sessionStorage` e `Storage`, com os valores do jsdom.

## 2. Technical Context

| Item | Decisão | Ref |
|---|---|---|
| Correção | reposição no setup | C-6101 |
| Chaves | as três juntas | RF-6101, spec §9 |
| Testes existentes | inalterados | RF-6102 |
| Versão | nenhuma | C-6102 |

## 3. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| Vitest futuro deixar de expor `globalThis.jsdom` | o bloco vira no-op e a falha volta no Node 25+ | guard explícito; a falha volta visível, não silenciosa |
| `Storage` de um realm e instância de outro | spy de `Storage.prototype` não pega | trocar os três juntos |
| Node 20 do CI | regressão | o bloco regrava os mesmos objetos; CI do PR confirma |

## Scope Lock

### IN

- Setup dos testes do web e do desktop.

### OUT

- código de produção; testes existentes; configuração do Vitest; CI; versões de Node e dependências.

### Allowed Paths

- `apps/web/src/test/setup.ts`
- `apps/desktop/src/test/setup.ts`
- `spec-kit/specs/061-testes-storage-node-26/**`

### Prohibited Paths

- `apps/web/src/**` exceto `src/test/setup.ts`, `apps/desktop/src/**` exceto `src/test/setup.ts`,
  `apps/*/vitest.config.ts`, `apps/*/package.json`, `apps/backend/**`, `packages/**`, `package.json`,
  `package-lock.json`, `.github/**`, `spec-kit/docs/adrs/**`, `docs/**`

### Dependencies

- Nenhuma nova.

### Non-Goals

- Matriz com Node 26 no CI.
- Atualizar o Vitest ou o jsdom.

## 4. Constitution Check

- [x] Princípio I: spec READY, clarify CLOSED.
- [x] Princípio II: nenhuma regra de autorização muda.
- [x] Princípio III: SFU intocada.
- [x] Princípio IV: nenhuma meta de desempenho declarada.
- [x] Princípio V: nenhum contrato muda.
- [x] Princípio VI: Scope Lock e paths por task.
- [x] Princípio VII: mudança restrita ao setup dos testes.
- [ ] Princípio VIII: converge ao final (T6103).

## 5. Decision Log

| Data | Decisão | Ref |
|---|---|---|
| 2026-12-14 | Repor o storage do jsdom no setup | C-6101 |
| 2026-12-14 | Branch e PR da/para a `main`; IDs `610x`; sem incremento | C-6102 |
