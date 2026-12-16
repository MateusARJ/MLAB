# Plan: Teste de Carga da SFU no CI

Feature: `063-loadtest-no-ci`
Status: READY
Spec: `./spec.md`
Clarify: `./clarify.md` (C-6301 a C-6305)

## 1. Summary

Um workflow `loadtest.yml` com um job `loadtest` em `ubuntu-latest` e `strategy.matrix` de 3 perfis (`fail-fast: false`):
`actions/checkout@v4`, `actions/setup-go@v5` com `go-version-file: apps/backend/go.mod`, passo com
`working-directory: apps/backend` que roda o mesmo comando do script `test:load` (`go test -tags loadtest -run
TestLoad_SFUFanout -v -count=1 -timeout 10m ./internal/webrtc/`) com `MLAB_LOADTEST_FPS`, `_MBPS`, `_LIMITED_PCT`,
`_SUBSCRIBERS` e `MLAB_LOADTEST_OUT=$RUNNER_TEMP/loadtest-<perfil>.json`. Passo final `if: always()` escreve a tabela no
`$GITHUB_STEP_SUMMARY` com `jq` (campos `fps_min`, `fps_mean`, `loss_max_pct`, `forward_latency_p95_ms`, `join_p95_ms`,
`join_keyframe_p95_ms`, `switch_count`, `process_cpu_pct_of_host`, `num_cpu`) e imprime o JSON; sem o arquivo, escreve
"sem resultado". Sem npm install. Depois, documentação e linha de base.

## 2. Technical Context

| Item | Decisão | Ref |
|---|---|---|
| Disparo inicial | `workflow_dispatch` e `pull_request` só pelo próprio workflow | C-6304 |
| Perfis | matriz de 3 jobs isolados (faixa UDP) | RF-6302 |
| Critério | o do teste local | C-6301 |
| Resultado | resumo + log, sem artefato | RF-6303 |
| Versão | nenhuma | C-6305 |

## 3. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| Runner sem CPU para 58 FPS | job vermelho estável | C-6301: registrar e investigar; gatilho de PR só após calibrar |
| JSON ausente | `jq` mascara o erro real | guarda `[ -f ]` e linha "sem resultado" |
| Faixa UDP compartilhada | rodada contaminada | um perfil por job; nenhum `go test ./...` no mesmo job |
| Filtro `paths` e check obrigatório | PR fica pendente | pré-requisito da promoção (C-6303) |

## Scope Lock

### IN

- Workflow `loadtest.yml`; README do load-test; linha de base em `docs/metrics/`; notas de sincronização na 001 e na ADR 0003.

### OUT

- Código de produção e testes em `apps/**`; `build-all.yml`; correção do A-1; check obrigatório.

### Allowed Paths

- `.github/workflows/loadtest.yml`
- `docs/load-test/**`
- `docs/metrics/**`
- `spec-kit/specs/063-loadtest-no-ci/**`
- `spec-kit/specs/001-screen-share-core/plan.md` e `clarify.md` (só notas datadas de sincronização)
- `spec-kit/docs/adrs/0003-estrategia-de-testes-automatizados.md` (só a nota de atualização da linha 58)

### Prohibited Paths

- `apps/**`, `packages/**`, `.github/workflows/build-all.yml`, `package.json`, `package-lock.json`, `docs/requirements/**`,
  outras ADRs

### Dependencies

- `actions/checkout@v4`, `actions/setup-go@v5` (as do `build-all.yml`) e `jq` do runner. Nenhuma nova.

### Non-Goals

- Carga no WebSocket, áudio, critério de tempo de entrada, correção do A-1, runner maior, matriz de SO.

## 4. Constitution Check

- [x] Princípio I: spec READY, clarify CLOSED.
- [x] Princípio II: nenhuma regra de autorização muda.
- [x] Princípio III: SFU intocada; o teste valida o encaminhamento sem reencode.
- [x] Princípio IV: nenhuma meta declarada sem medição; a linha de base vem da T6303.
- [x] Princípio V: nenhum contrato muda.
- [x] Princípio VI: Scope Lock e paths por task.
- [x] Princípio VII: mudança restrita a CI e docs.
- [x] Princípio VIII: converge ao final (T6305).

## 5. Decision Log

| Data | Decisão | Ref |
|---|---|---|
| 2026-12-16 | Critérios do CI = critérios locais | C-6301 |
| 2026-12-16 | Dispatch e PR só pelo próprio arquivo na T6301; paths de webrtc/signaling após calibrar (emenda: dispatch só funciona com o arquivo na `main`) | C-6304 |
| 2026-12-16 | Feature 063 antes da de simulcast; sem incremento; sem espelho em `docs/requirements` | C-6305 |
