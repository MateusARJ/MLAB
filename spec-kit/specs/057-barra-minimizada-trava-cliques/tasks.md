# Tasks: Cliques Travados depois de Minimizar a Barra Flutuante

Feature: `057-barra-minimizada-trava-cliques`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados
Status: IN PROGRESS

Regras:
- `npx vitest run` e lint de tipos em `apps/desktop` verdes antes de marcar `[x]`;
- um commit atômico por task, com `Ref: T570x`.

### T5701 — Hover da barra pela posição do ponteiro
[x] T5701
Allowed Paths: `apps/desktop/src/renderer/components/FloatingAnnotationOverlay.tsx`,
`apps/desktop/src/renderer/components/FloatingAnnotationOverlay.test.tsx`,
`spec-kit/specs/057-barra-minimizada-trava-cliques/tasks.md`
Prohibited Paths: `apps/desktop/src/main/**`, `apps/web/**`, `apps/backend/**`, `packages/**`, `package.json`
Checks:
- [x] Minimizar com o Cursor e a bolinha longe do ponteiro pede click-through sem `mouseLeave` (RF-5701).
- [x] Expandir longe do ponteiro pede click-through; sob o ponteiro continua capturando (RF-5701).
- [x] `mousemove` no `window` fora da barra corrige o hover preso (RF-5702).
- [x] `V` depois de minimizar pede click-through (RF-5703).
- [x] Ferramenta de desenho continua capturando ao minimizar.
- [x] Testes existentes do overlay e do `annotationOverlayWindow` verdes (RNF-5701).
- [x] Sem IPC repetido quando o hover não muda (RNF-5702).
- [x] Verificação manual no Windows: minimizar sem mover o mouse e clicar em outra janela (validada pelo
  responsável no app real em 2026-12-04, registrada no `converge.md`).

### T5702 — Converge
[x] T5702
Depends On: T5701
Allowed Paths: `spec-kit/specs/057-barra-minimizada-trava-cliques/**`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`, `spec-kit/docs/adrs/**`
Checks:
- [x] `converge.md` com evidências, desvios e impacto de versão (PATCH, C-5702).
- [x] `npm run spec:check -- spec-kit/specs/057-barra-minimizada-trava-cliques` com PASS.

### T5703 — Versão
[ ] T5703
Depends On: T5702
Allowed Paths: `package.json`, `package-lock.json`, `apps/*/package.json`, `packages/*/package.json`,
`spec-kit/specs/057-barra-minimizada-trava-cliques/tasks.md`
Prohibited Paths: `apps/**/src/**`, `packages/**/src/**`, `.github/**`
Checks:
- [ ] `npm run bump -- patch` e `npm run version:check`; commit `chore(release): versao 2.3.4`.
