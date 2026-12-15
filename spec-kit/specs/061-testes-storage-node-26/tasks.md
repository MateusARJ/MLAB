# Tasks: Storage do jsdom nos Testes com Node 25+

Feature: `061-testes-storage-node-26`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados
Status: READY

Regras:
- `npx vitest run` verde no app da task, com Node 26 local, antes de marcar `[x]`;
- um commit atômico por task, com `Ref: T610x` e `Refs #188`.

### T6101 — Storage do jsdom no setup do web
[x] T6101
Allowed Paths: `apps/web/src/test/setup.ts`, `spec-kit/specs/061-testes-storage-node-26/tasks.md`
Prohibited Paths: `apps/web/src/**` exceto `src/test/setup.ts`, `apps/web/vitest.config.ts`,
`apps/web/package.json`, `apps/desktop/**`, `apps/backend/**`, `packages/**`
Checks:
- [x] `localStorage`, `sessionStorage` e `Storage` repostos do jsdom, só quando `globalThis.jsdom` existe (RF-6101).
- [x] Nenhum `*.test.ts(x)` alterado (RF-6102); nenhuma dependência nova (RNF-6101).
- [x] `npx vitest run` em `apps/web` verde, incluindo o teste "armazenamento indisponível" (RNF-6102).
- [x] `npx tsc --noEmit` em `apps/web` sem erro novo.

### T6102 — Storage do jsdom no setup do desktop
[x] T6102
Depends On: T6101
Allowed Paths: `apps/desktop/src/test/setup.ts`, `spec-kit/specs/061-testes-storage-node-26/tasks.md`
Prohibited Paths: `apps/desktop/src/**` exceto `src/test/setup.ts`, `apps/desktop/vitest.config.ts`,
`apps/desktop/package.json`, `apps/web/**`, `apps/backend/**`, `packages/**`
Checks:
- [x] Mesmo bloco da T6101 (RF-6101).
- [x] Nenhum `*.test.ts(x)` alterado (RF-6102); nenhuma dependência nova (RNF-6101).
- [x] `npx vitest run` em `apps/desktop` verde, incluindo `createCursorMaskedTrack.test.ts` (RNF-6102).
- [x] Typecheck do renderer do desktop sem erro novo.

### T6103 — Converge
[ ] T6103
Depends On: T6102
Allowed Paths: `spec-kit/specs/061-testes-storage-node-26/**`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`, `spec-kit/docs/adrs/**`
Checks:
- [ ] `converge.md` com evidências e impacto de versão (nenhum, C-6102).
- [ ] `npx turbo run test` verde com Node 26.
- [ ] `npm run spec:check -- spec-kit/specs/061-testes-storage-node-26` com PASS.
