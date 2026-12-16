# Converge: Teste de Carga da SFU no CI

Feature: `063-loadtest-no-ci`
Status: DONE
Branch: `ci/loadtest-automatizado`, a partir da `main` @ `b602e9d` (2.8.0). PR #206.

## 1. Evidências

- **Workflow:** `.github/workflows/loadtest.yml`, três perfis em jobs isolados, `workflow_dispatch` e `pull_request`
  (paths de `webrtc`, `signaling`, `go.mod`, `go.sum` e o próprio arquivo).
- **Execução do PR:** run 49786555681 (3 jobs verdes, tabela no resumo) e run 49850378179 com os paths ampliados (3 jobs
  verdes). Os 3 perfis também passaram em 5 execuções seguidas (15 de 15), ver `docs/metrics/loadtest-2026-12.md`.
- **Documentação:** `docs/load-test/README.md` com as 9 variáveis, simulcast e PLI, critérios atuais, aviso da faixa UDP,
  seção "No CI" e limites conhecidos; nota de atualização na C-07 e no plan §8 da 001 e na ADR 0003 (linha 58).
- **Local (Windows de desenvolvimento):** com a máquina sob carga os perfis reprovaram de forma intermitente (desvio #207);
  com a máquina ociosa os 3 perfis passaram 6 de 6. Causa: concorrência por CPU (T6306).
- `npm run spec:check -- spec-kit/specs/063-loadtest-no-ci`: PASS. `npm run version:check`: 2.8.0.
- Diff contra a `main`: só `.github/workflows/loadtest.yml`, `docs/**` e `spec-kit/**`; `apps/`, `packages/` e
  `build-all.yml` intocados.

## 2. Requisitos

| Requisito | Evidência |
|---|---|
| RF-6301 | `workflow_dispatch` com `subscribers`, `fps`, `simulcast`, `limited_pct` em `loadtest.yml` |
| RF-6302 | `strategy.matrix` de 3 perfis, `fail-fast: false`; runs 49786555681 e 49850378179 |
| RF-6303 | passo "Resumo do resultado" (`if: always()`, guarda de JSON ausente); tabela vista nos 3 perfis; sem artefato |
| RF-6304 | `pull_request` com os paths da spec; run 49850378179 disparada pelo PR |
| RF-6305 | `docs/load-test/README.md`, 001 C-07 e plan §8, ADR 0003 (T6302); nota da causa da reprovação local (T6306) |
| RNF-6301 | critérios iguais aos locais; nenhum afrouxado; 15 de 15 jobs verdes |
| RNF-6302 | só `actions/checkout@v4` e `actions/setup-go@v5` (as do `build-all.yml`) e `jq` do runner |
| RNF-6303 | `permissions: contents: read`, `concurrency` por ref, `timeout-minutes: 20` |
| RNF-6304 | `git diff --stat main` sem `apps/**`, `packages/**` e `build-all.yml` |
| RN-6301 | o job não é check obrigatório; promoção fora da feature (C-6303) |

## 3. Desvios registrados

- #204: entradas simultâneas de alunos serializadas na sala e no hub (A-1; não bloqueante).
- #205: a T5913 da 059 reserva a ADR 0015, já usada (não bloqueante).
- #207: o teste de carga reprova localmente no Windows e passa no CI (não bloqueante). Resolvida na T6306: concorrência por CPU.

## 4. Trabalho restante

- **Pós-merge (feito em 2026-12-16):** `workflow_dispatch` com 120 assinantes (run 49852422242, `main` @ `5269826`): os 3
  jobs falharam com "esperado 120 assinantes recebendo mídia" (obtido 101 a 102, limite da faixa UDP de 101 portas) e o
  resumo saiu mesmo assim ("Conectados | 101/120").
- Promover o job a check obrigatório depois de 10 execuções verdes seguidas, com job de guarda ou sem filtro de `paths`
  (C-6303), em decisão própria.
- A feature de qualidade do simulcast (064) usa `docs/metrics/loadtest-2026-12.md` como "antes".
- Fora do escopo: A-1 (#204), carga de WebSocket, áudio, critério de tempo de entrada.

## 5. Impacto de versão

**Nenhum** (C-6305): só `ci`, `docs` e `spec-kit/**`; nada do instalador muda (`docs/versionamento.md` §2).
