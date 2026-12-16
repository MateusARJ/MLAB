# Tasks: Teste de Carga da SFU no CI

Feature: `063-loadtest-no-ci`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados
Status: DONE

Regras:
- cada task só é `[x]` depois dos checks; um commit atômico por task, com `Ref: T630x` e, quando houver, `Refs #204`/`#205`;
- branch `ci/loadtest-automatizado`; sem incremento de versão.

### T6301 — Workflow `loadtest.yml` (dispatch e PR pelo próprio arquivo)
[x] T6301
Allowed Paths: `.github/workflows/loadtest.yml`, `spec-kit/specs/063-loadtest-no-ci/tasks.md`
Prohibited Paths: `apps/**`, `packages/**`, `.github/workflows/build-all.yml`, `docs/**`
Checks:
- [x] `workflow_dispatch` com `subscribers`, `fps`, `simulcast`, `limited_pct` (RF-6301).
- [x] `pull_request` para a `main` só com `paths: .github/workflows/loadtest.yml` (RF-6304, C-6304).
- [x] Matriz de 3 perfis, `fail-fast: false`, um job por perfil (RF-6302).
- [x] `permissions: contents: read`, `concurrency` por ref, `timeout-minutes` (RNF-6303); só actions do `build-all.yml` (RNF-6302).
- [x] Resumo `if: always()` com guarda de JSON ausente; sem artefato (RF-6303).
- [x] Revisão do YAML; execução 49786555681 do PR #206 com os 3 perfis verdes (4 vCPU) e a tabela no resumo.

### T6302 — Realinhar a documentação
[x] T6302
Depends On: T6301
Allowed Paths: `docs/load-test/**`, `spec-kit/specs/001-screen-share-core/plan.md`,
`spec-kit/specs/001-screen-share-core/clarify.md`, `spec-kit/docs/adrs/0003-estrategia-de-testes-automatizados.md`,
`spec-kit/specs/063-loadtest-no-ci/tasks.md`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`, `docs/requirements/**`, outras ADRs
Checks:
- [x] README: 9 variáveis, simulcast e PLI, critérios atuais, aviso da faixa UDP, seção "No CI", limites conhecidos (RF-6305).
- [x] 001 C-07: emenda datada (critérios da 059; execução automática na 063); plan §8 e Decision Log atualizados.
- [x] ADR 0003 linha 58: nota de atualização (T020 → T034, `loadtest_test.go`); aprovação explícita no PR.
- [x] `npm run test:load -w @mlab/backend` local nos 3 perfis conferido contra o README (no Windows local só o perfil de limitados passou; desvio #207, não bloqueante).

### T6303 — Linha de base
[x] T6303
Depends On: T6301, T6302
Allowed Paths: `docs/metrics/**`, `spec-kit/specs/063-loadtest-no-ci/tasks.md`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`
Checks:
- [x] `docs/metrics/loadtest-2026-12.md` com a linha de base local (bloco B da 059) e 5 execuções do runner por perfil, com `num_cpu` e FPS/p95.
- [x] Perfil que falha (nenhum falhou: 15 de 15 jobs verdes; C-6301 não acionada) de forma estável registrado e tratado pela C-6301 (sem afrouxar o critério).

### T6304 — Ampliar os paths do gatilho em PR
[x] T6304
Depends On: T6303
Allowed Paths: `.github/workflows/loadtest.yml`, `spec-kit/specs/063-loadtest-no-ci/tasks.md`
Prohibited Paths: `apps/**`, `packages/**`, `.github/workflows/build-all.yml`
Checks:
- [x] `paths` do `pull_request` ampliados para `apps/backend/internal/webrtc/**`, `apps/backend/internal/signaling/**`, `apps/backend/go.mod` e `apps/backend/go.sum`, além do workflow (RF-6304); os 3 perfis seguem verdes.
- [x] Só executar se a T6303 mostrar os 3 perfis estáveis no runner; senão parar e decidir (C-6301).

### T6305 — Converge
[ ] T6305
Depends On: T6304
Allowed Paths: `spec-kit/specs/063-loadtest-no-ci/**`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`, `spec-kit/docs/adrs/**`
Checks:
- [x] `converge.md` com evidências, desvios registrados (#204, #205) e impacto de versão (nenhum, C-6305).
- [x] `npm run spec:check -- spec-kit/specs/063-loadtest-no-ci` com PASS.
- [x] Depois do merge: dispatch com 120 assinantes falha e ainda gera resumo (run 49852422242: 101/120 conectados).

### T6306 — Registrar a causa da reprovação local (#207)
[x] T6306
Depends On: T6303
Allowed Paths: `docs/load-test/README.md`, `docs/metrics/loadtest-2026-12.md`, `spec-kit/specs/063-loadtest-no-ci/**`
Prohibited Paths: `apps/**`, `packages/**`, `.github/**`, `spec-kit/docs/adrs/**`
Checks:
- [x] README e `docs/metrics/loadtest-2026-12.md` dizem que a reprovação local era concorrência por CPU e que com a máquina ociosa os 3 perfis passaram 6 de 6 (RF-6305).
- [x] `converge.md` com o desvio #207 resolvido e a nova tarefa.
- [x] `npm run spec:check -- spec-kit/specs/063-loadtest-no-ci` com PASS.
