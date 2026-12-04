# Plan: Cliques Travados depois de Minimizar a Barra Flutuante

Feature: `057-barra-minimizada-trava-cliques`
Status: READY
Spec: `./spec.md`
Clarify: `./clarify.md` (C-5701, C-5702)

## 1. Summary

```text
window mousemove (fora de arraste) ──► lastPointerRef = (x, y) ──► syncToolbarHover(x, y)
clique Minimizar / bolinha        ──► lastPointerRef = (x, y)
useLayoutEffect [collapsed, toolbarPos] ──► syncToolbarHover(lastPointerRef)

syncToolbarHover: over = ponto em toolbarRef ∪ paletteRef (barra visível)
                  se over ≠ isHoveringToolbarRef → atualiza e updateIgnoreMouse(activeTool)
```

1. `apps/desktop/src/renderer/components/FloatingAnnotationOverlay.tsx`:
   - `lastPointerRef` com a última posição do ponteiro no overlay;
   - `syncToolbarHover(x, y)`: compara o ponto com os retângulos da barra e do popover (mesma união do
     `reportToolbarRect`), ignora durante o arraste e com a barra oculta; só chama `updateIgnoreMouse` quando o hover
     muda (RNF-5702);
   - listener `mousemove` no `window` (RF-5702);
   - `handleMinimizeToolbar` e `handleExpandToolbar` guardam a posição do clique;
   - `useLayoutEffect` em `collapsed`/`toolbarPos`, depois dos efeitos de posição, que recalcula o hover (RF-5701).
2. `apps/desktop/src/renderer/components/FloatingAnnotationOverlay.test.tsx`: `describe` novo da 057.

## 2. Technical Context

| Item | Decisão | Ref |
|---|---|---|
| Fonte do hover | enter/leave do React + recálculo pela posição | C-5701 |
| Posição do ponteiro | `mousemove` no `window` (no Windows o `forward: true` já entrega) e posição do clique | RF-5701 |
| IPC | `setAnnotationOverlayIgnoreMouse` só quando o pedido muda (dedupe existente) | RNF-5702 |
| Versão | PATCH (2.3.3 → 2.3.4) | C-5702 |

## 3. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| Recálculo durante o arraste solta a barra | arraste quebra | ignora com `isDraggingToolbarRef` |
| `mousemove` a 60 Hz | IPC excessivo | só atualiza quando o hover muda |
| jsdom sem layout | teste não prova o caso real | `getBoundingClientRect` mockado como nos testes da 026 + teste manual no Windows |

## Scope Lock

### IN

- cálculo do hover da barra flutuante no renderer do overlay.

### OUT

- processo principal, hit-test/região X11 do Linux, IPC, contratos, posições da barra.

### Allowed Paths

- `apps/desktop/src/renderer/components/FloatingAnnotationOverlay.tsx`
- `apps/desktop/src/renderer/components/FloatingAnnotationOverlay.test.tsx`
- `spec-kit/specs/057-barra-minimizada-trava-cliques/**`
- só na T5703, via `npm run bump`: `package.json`, `package-lock.json`, `apps/*/package.json`, `packages/*/package.json`

### Prohibited Paths

- `apps/desktop/src/main/**`, `apps/web/**`, `apps/backend/**`, `packages/**`
- `spec-kit/docs/adrs/**`, `.github/**`, `docs/**`

### Dependencies

- Nenhuma nova.

### Non-Goals

- mudar quando o overlay captura com ferramentas de desenho;
- mudar o hit-test do Linux.

## 4. Constitution Check

- [x] Princípio I: spec READY, clarify CLOSED.
- [x] Princípio II: nenhuma regra de autorização muda.
- [x] Princípio III: SFU intocada.
- [x] Princípio IV: nenhuma meta de desempenho declarada.
- [x] Princípio V: nenhum contrato muda.
- [x] Princípio VI: Scope Lock e paths por task.
- [x] Princípio VII: mudança restrita ao componente do overlay.
- [ ] Princípio VIII: converge ao final (T5702).

## 5. Decision Log

| Data | Decisão | Ref |
|---|---|---|
| 2026-12-04 | Corrigir no renderer, hover pela posição do ponteiro | C-5701 |
| 2026-12-04 | Uma feature, um PR, IDs `570x`, PATCH | C-5702 |
