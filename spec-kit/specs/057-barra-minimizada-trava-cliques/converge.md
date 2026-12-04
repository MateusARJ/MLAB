# Converge: Cliques Travados depois de Minimizar a Barra Flutuante

Feature: `057-barra-minimizada-trava-cliques`
Status: DONE
Branch: `fix/barra-minimizada-trava-cliques`, a partir da `main` @ `19ee0ad` (2.3.3)

## 1. Evidências

- Os testes novos da 057 falharam antes da correção (4 de 5; o de ferramenta de desenho já passava), reproduzindo o
  relato: depois de minimizar, o último pedido ao main era `ignore=false` (overlay capturando a tela inteira), mesmo
  com `V`.
- Depois da correção (`04c1d86`): `apps/desktop` `npx vitest run` — 35 arquivos, 416 testes verdes (5 novos no
  `describe` da 057); `npm run lint` (`tsc --noEmit`) verde.

## 2. Requisitos

| Requisito | Evidência |
|---|---|
| RF-5701 | `useLayoutEffect` em `collapsed`/`toolbarPos` + posição do clique; testes "minimizar com a bolinha longe..." e "expandir longe do ponteiro..." |
| RF-5702 | listener `mousemove` no `window` → `syncToolbarHover`; teste "movimento do mouse fora da barra..." |
| RF-5703 | teste "V depois de minimizar mantém o click-through" |
| RNF-5701 | 411 testes anteriores verdes (overlay 026/009/017 e `annotationOverlayWindow`); main não mudou |
| RNF-5702 | `syncToolbarHover` só chama `updateIgnoreMouse` quando o hover muda; mesmo teste do RF-5702 conta as chamadas |
| RNF-5703 | nenhuma dependência nova |

## 3. Desvios registrados

- Nenhum.

## 4. Trabalho restante

- Nenhum. Verificação manual no Windows feita pelo responsável no app real em 2026-12-04: com a transmissão ativa,
  minimizar a barra sem mover o mouse e clicar em outra janela funcionou; o fluxo completo do teste manual (`Alt+H`,
  expandir de volta, ferramenta de desenho até escolher `V`) também.

## 5. Impacto de versão

**PATCH** (C-5702): correção sem capacidade nova nem contrato. 2.3.3 → 2.3.4.
