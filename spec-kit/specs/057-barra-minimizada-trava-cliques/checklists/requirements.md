# Checklist de Requisitos: Cliques Travados depois de Minimizar a Barra Flutuante

Feature: `057-barra-minimizada-trava-cliques`
Status: APPROVED

## Completude

- [x] Cada requisito (RF-5701 a RF-5703, RNF-5701 a RNF-5703) tem task.
- [x] Ambiguidades fechadas (C-5701, C-5702): local da correção, entrega e versão.
- [x] Evidência registrada: `updateIgnoreMouse`, `handleToolbarMouseEnter/Leave`, `handleMinimizeToolbar`
  (`FloatingAnnotationOverlay.tsx`) e `applyIgnoreMouse` (`annotationOverlayWindow.ts`).
- [x] Edge cases cobertos: sem posição conhecida, popover aberto, arraste, MLab em foco, ferramenta de desenho.

## Coerência

- [x] 026 (RF-2601 a RF-2606): posições da bolinha e da barra não mudam.
- [x] 009 (RF-901, RF-902, RNF-901): main e hit-test do Linux não mudam.
- [x] PATCH coerente com `docs/versionamento.md` §2 (correção).

## Viabilidade

- [x] `forward: true` do Windows entrega `mousemove` ao renderer em click-through; com captura a janela recebe direto.

## Resultado

APPROVED
