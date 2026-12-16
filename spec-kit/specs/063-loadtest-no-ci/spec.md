# Spec: Teste de Carga da SFU no CI

Status: READY
Feature ID: `063-loadtest-no-ci`
Origem: análise do plano do teste de carga automatizado (2026-12-16), issues #204 (A-1) e #205 (numeração de ADR).
Muda só CI e documentação; não muda código de `apps/`, contrato nem ADR.

## 1. Objetivo

O teste de carga real da SFU (`TestLoad_SFUFanout`, T034 da 001) roda sozinho no GitHub Actions, num workflow próprio,
com os mesmos critérios do teste local, e deixa o resultado legível no resumo do job. Os documentos do teste passam a
descrever o que o código faz hoje.

## 2. Contexto

Verificado em 2026-12-16 na `main` @ `b602e9d` (2.8.0):

- O teste é "automatizado" só no nome: roda à mão com `npm run test:load -w @mlab/backend`; `build-all.yml` não o executa.
- `loadtest_test.go:882-903` reprova com FPS mínimo dos bons < 29 (perfil 30) ou < 58 (perfil 60), perda máxima >= 2%,
  bons fora da camada de topo ou com descida, limitados que não descem, ou troca de camada > 2 s (RNF-5901, RNF-5903).
  O README e a C-07 da 001 ainda dizem "FPS mínimo < 25".
- O código lê 9 variáveis `MLAB_LOADTEST_*`; o README documenta 6 (faltam `SIMULCAST`, `LIMITED_PCT`, `LOSS_PCT`).
- A SFU usa a faixa UDP 50000–50100 (101 portas), a mesma do `go test ./...`; rodar os dois juntos contaminou uma
  rodada em 2026-11-01. O teste exige job próprio.
- O CI tem cota de armazenamento menor que um run (#80, #112, #123): sem artefatos.

## 3. Escopo

### Incluído

- Workflow `.github/workflows/loadtest.yml`: disparo manual e em PR para a `main` (primeiro só pelo próprio arquivo; os
  paths de `webrtc`/`signaling` entram depois da calibração).
- Realinhamento de `docs/load-test/README.md`, da C-07 e do §8 da 001 e da nota da ADR 0003.
- Linha de base em `docs/metrics/loadtest-2026-12.md`.

### Não incluído

- Carga no WebSocket/sinalização, áudio (Opus), critério para tempo de entrada, correção do A-1 (#204).
- Código de `apps/**` e `packages/**`, e `build-all.yml`.
- Tornar o job check obrigatório.

## 4. Atores

- **Mantenedor**: dispara o workflow, lê o resumo e compara com a linha de base.

## 5. User Stories

### US-6301 — Rodar a carga no CI

Como mantenedor, quero rodar o teste de carga da SFU no Actions com um clique, para medir sem depender da minha máquina.

- Dado um `workflow_dispatch`, quando informo assinantes, FPS, simulcast e % de limitados, então os 3 perfis rodam e
  cada um mostra a tabela de resultados no resumo.
- Dado um perfil que reprova, então o job falha e o resumo ainda sai.

### US-6302 — Ver regressão em PR

Como mantenedor, quero que um PR que mexe na SFU ou na sinalização rode a carga, para ver regressão antes do merge.

## 6. Requisitos Funcionais

- RF-6301: o workflow roda por `workflow_dispatch` com entradas `subscribers` (padrão 40), `fps`, `simulcast` e
  `limited_pct`.
- RF-6302: três perfis, cada um num job isolado (matriz, `fail-fast: false`): 30 FPS/4 Mbps; 60 FPS/6 Mbps; 30 FPS/4 Mbps
  com 25% de assinantes limitados.
- RF-6303: cada job grava o resumo em `$GITHUB_STEP_SUMMARY` (conectados, FPS mín/média, perda máx, p95 de encaminhamento,
  entrada p95, 1º keyframe p95, trocas de camada, CPU, `num_cpu`) e imprime o JSON no log, sem artefato. O resumo sai
  mesmo com o teste falhando ou sem JSON.
- RF-6304: o workflow roda em `pull_request` para a `main`. Desde a T6301 só quando o PR altera o próprio workflow (o
  GitHub só dispara `workflow_dispatch` de arquivo que já está na `main`; isto permite testar na branch). Depois da
  calibração (T6304), também quando altera `apps/backend/internal/webrtc/**`, `apps/backend/internal/signaling/**`,
  `apps/backend/go.mod` ou `apps/backend/go.sum` (C-6304).
- RF-6305: README, C-07, plan §8 da 001 e nota da ADR 0003 descrevem os critérios, as 9 variáveis, o simulcast/PLI, o
  aviso da faixa UDP, o CI e os limites conhecidos.

## 7. Requisitos Não Funcionais

- RNF-6301 — critério: os mesmos do teste local; nada é afrouxado no runner.
- RNF-6302 — dependências: nenhuma nova; `actions/checkout@v4` e `actions/setup-go@v5`, como no `build-all.yml`.
- RNF-6303 — segurança e custo: `permissions: contents: read`, `concurrency` por ref com cancelamento, `timeout-minutes`.
- RNF-6304 — isolamento: `build-all.yml` e `apps/**` não mudam.

## 8. Regras de Negócio

- RN-6301: o job não é check obrigatório até 10 execuções verdes seguidas (decisão de promoção fora desta feature).

## 9. Estados e Erros

| Situação | Resultado |
|---|---|
| perfil reprova o critério | job vermelho, resumo com a tabela |
| teste termina sem gravar o JSON (pânico/timeout) | job vermelho, resumo com "sem resultado" |
| `subscribers` > 100 | assinantes sem porta UDP não conectam; o job falha (limite conhecido) |

## 10. Limites conhecidos

- O teste chama a SFU direto, sem o hub: não mede o chat parado durante entradas (A-1, #204) e não limita o tempo de entrada.
- Sem áudio, sem carga de WebSocket; RTT, ponta a ponta e CPU isolada seguem manuais.
- Runner do Actions tem menos CPU que a máquina do desenvolvedor; ver C-6301.

## 11. Dados/Contratos impactados

- Nenhum.

## 12. Critérios de Sucesso

- Os 3 perfis verdes no `workflow_dispatch` com 40 assinantes; resumo com a tabela; teste negativo com 120 assinantes falha
  e ainda gera resumo; `npm run spec:check` verde.
