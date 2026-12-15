# Converge: Storage do jsdom nos Testes com Node 25+

Feature: `061-testes-storage-node-26`
Status: DONE
Branch: `fix/testes-storage-node-26`, a partir da `main` @ `e9a2441` (2.7.0)

## 1. Evidências

Ambiente local: Node v26.15.0, Vitest 2.1.9, jsdom 24.1.3, Go 1.27.5.

- Antes (código da `main`):
  - `apps/web`: `npx vitest run src/pages/Room.test.tsx` deu 7 falhas e 41 testes passando
    (`Cannot read properties of undefined (reading 'clear')`, `Room.test.tsx:762` e `:769`);
  - `apps/desktop`: `createCursorMaskedTrack.test.ts` deu 3 falhas (`reading 'removeItem'`, `:23` e `:29`).
- Depois:
  - `apps/web`: `npx vitest run` com 8/8 arquivos e 116/116 testes verdes, inclusive
    "armazenamento indisponível não quebra a sala" (spy em `Storage.prototype`);
  - `apps/desktop`: `npx vitest run` com 46/46 arquivos e 543/543 testes verdes;
  - `npx tsc --noEmit` sem erro no web e no desktop;
  - `npx turbo run test` com 5/5 tarefas verdes (web, desktop e backend).
- Node 20: coberto pelo CI do PR (`build-all.yml`).

## 2. Requisitos

| Requisito | Evidência |
|---|---|
| RF-6101 | bloco em `apps/web/src/test/setup.ts` e `apps/desktop/src/test/setup.ts`: `defineProperty` de `localStorage`, `sessionStorage` e `Storage` a partir de `globalThis.jsdom.window`, só quando ele existe |
| RF-6102 | nenhum `*.test.ts(x)` alterado (`git diff --stat main` mostra só os dois `setup.ts` e a feature) |
| RNF-6101 | nenhum `package.json` nem lockfile alterado |
| RNF-6102 | suítes verdes no Node 26 local (§1); Node 20 no CI do PR |

## 3. Desvios registrados

- Nenhum.

## 4. Trabalho restante

- Nenhum nesta feature. Fecha a issue #188.
- Fora do escopo (Non-Goals do plan): matriz com Node 26 no CI e atualização do Vitest.

## 5. Impacto de versão

**Nenhum** (C-6102): só setup de teste, nada do instalador muda (`docs/versionamento.md` §2).
