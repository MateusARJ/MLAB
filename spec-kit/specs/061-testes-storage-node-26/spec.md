# Spec: Storage do jsdom nos Testes com Node 25+

Status: READY
Feature ID: `061-testes-storage-node-26`
Origem: issue #188, desvio registrado na feature 058 (web) e na 060 (desktop). Muda só o setup dos testes; não muda
regra de negócio, contrato nem ADR.

## 1. Objetivo

As suítes de teste do web e do desktop passam em qualquer Node aceito pelo `engines` (`>=20.0.0`), inclusive no Node
25+, que liga o Web Storage nativo por padrão.

## 2. Contexto

Verificado em 2026-12-14 na `main` @ `e9a2441` (2.7.0), com Node v26.15.0, Vitest 2.1.9 e jsdom 24.1.3:

- `apps/web`: `npx vitest run src/pages/Room.test.tsx` dá 7 falhas e 41 testes passando, todas no bloco
  `Room — tela cheia sem bordas (049)`, com `TypeError: Cannot read properties of undefined (reading 'clear')`.
- `apps/desktop`: `createCursorMaskedTrack.test.ts` dá 3 falhas com `reading 'removeItem'`. Os testes que usam só
  `sessionStorage` passam.
- Causa: o Node 25+ define no `globalThis` os getters `localStorage` e `sessionStorage` e a classe `Storage`, todos
  `configurable`. Sem `--localstorage-file`, `localStorage` devolve `undefined`. O ambiente `jsdom` do Vitest só copia
  para o global as chaves do jsdom que ainda não existem nele (ou que estão na lista fixa do Vitest), então as três do
  Node ficam e as do jsdom são encobertas.
- O CI (`.github/workflows/build-all.yml`) usa Node 20 e não vê a falha. O README pede "Node.js 20+".

## 3. Escopo

### Incluído

- Setup dos testes do web (`apps/web/src/test/setup.ts`) e do desktop (`apps/desktop/src/test/setup.ts`).

### Não incluído

- Código de produção, testes existentes, configuração do Vitest, versão do Node no CI e versão do Vitest.

## 4. Atores

- **Mantenedor**: roda `npx turbo run test` com o Node que tem instalado.

## 5. User Stories

### US-6101 — Suíte verde no Node atual

Como mantenedor, quero que os testes do web e do desktop passem no Node 20 a 26 sem flag nem configuração extra.

- Dado o Node 26 sem `--localstorage-file`, quando rodo as suítes do web e do desktop, então todas passam.
- Dado o Node 20 do CI, quando rodo as suítes, então elas continuam passando.
- Dado o teste "armazenamento indisponível" (049), que espiona `Storage.prototype`, então ele continua passando.

## 6. Requisitos Funcionais

- RF-6101: nos testes com ambiente `jsdom` do web e do desktop, `localStorage`, `sessionStorage` e `Storage` do global
  são os do jsdom do arquivo de teste, os três juntos.
- RF-6102: os arquivos `*.test.ts(x)` existentes não mudam.

## 7. Requisitos Não Funcionais

- RNF-6101 — dependências: nenhuma nova, nenhuma atualizada.
- RNF-6102 — regressão: `npx vitest run` verde no web e no desktop com Node 26 local; CI com Node 20 verde.

## 8. Estados e Erros

| Situação | Resultado |
|---|---|
| Node 20 a 24 (sem Web Storage nativo) | os três já são do jsdom; o setup os regrava com os mesmos objetos |
| Node 25+ sem `--localstorage-file` | o setup repõe os três do jsdom |
| teste com ambiente `node` (sem `globalThis.jsdom`) | o setup não faz nada |

## 9. Edge Cases

- `vi.spyOn(Storage.prototype, ...)` só pega o `localStorage` se a classe e a instância forem do mesmo jsdom; por isso
  os três são trocados juntos.

## 10. Dados/Contratos impactados

- Nenhum.

## 11. Critérios de Sucesso

- Node v26.15.0 local: web e desktop com todas as suítes verdes; `npx turbo run test` verde.
