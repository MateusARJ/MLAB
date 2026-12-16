# Clarify: Teste de Carga da SFU no CI

Feature: `063-loadtest-no-ci`
Status: CLOSED

Decisões registradas em 2026-12-16, na análise do plano pedida pelo responsável.

## C-6301 — Runner que não sustenta 29/58 FPS

- **Opções:** (A) afrouxar o critério no CI; (B) registrar e investigar, sem afrouxar; (C) runner maior.
- **Resposta:** **B**. O critério vem da 059 (RNF-5901); afrouxar esconde regressão. Se um perfil falhar de forma estável,
  registrar em `docs/metrics/loadtest-2026-12.md`, abrir issue e decidir fora desta feature (runner maior seria nova decisão).
- **Impacto em spec:** RNF-6301.

## C-6302 — Assinantes no CI

- **Resposta:** 40 (padrão do teste e meta mínima do projeto). A entrada `subscribers` permite mudar no dispatch.
- **Impacto em spec:** RF-6301.

## C-6303 — Promoção a check obrigatório

- **Resposta:** fora desta feature. Pré-requisito registrado: com filtro `paths` o check fica pendente nos PRs que não
  o disparam; antes de promover, usar job de guarda ou tirar o filtro.
- **Impacto em spec:** RN-6301.

## C-6304 — Ordem de entrega

- **Opções:** (A) `pull_request` nos paths finais e `workflow_dispatch` juntos; (B) só dispatch, calibrar, depois PR;
  (C) `workflow_dispatch` e `pull_request` só pelo próprio workflow, ampliando os paths depois de calibrar.
- **Resposta:** **C** (emenda de 2026-12-16; a escolha inicial era B). O runner pode não sustentar o perfil de 60 FPS, então
  os paths de `webrtc`/`signaling` só entram depois das 5 execuções da T6303 (evita vermelho em todo PR). Mas o GitHub
  só dispara `workflow_dispatch` de um workflow que já está na `main`; sem o gatilho de PR pelo próprio arquivo a T6301
  não poderia ser testada antes do merge. T6301 traz os dois gatilhos (PR só pelo próprio arquivo); T6304 amplia os paths.
- **Impacto em spec:** RF-6304.

## C-6305 — Entrega, faixa de IDs e versão

- **Entrega:** uma feature e um PR, branch `ci/loadtest-automatizado`, da `main` para a `main` (ADR 0011).
- **Faixa de IDs:** `US-630x`, `RF-630x`, `RNF-630x`, `RN-630x`, `C-630x`, `T630x`. Esta feature vem antes da de
  qualidade do simulcast (que passa a 064): a linha de base da T6303 é o "antes" dela.
- **Espelho em `docs/requirements/**`:** não criado. As features 058 a 062 não o criaram e os arquivos de lá usam IDs
  legados (RF0xx); mantém-se a prática.
- **Impacto de versão:** **nenhum** (só `ci`, `docs`, `spec-kit/**`; `docs/versionamento.md` §2).

## Resultado

CLOSED: C-6301 a C-6305 respondidas, sem ambiguidade em aberto.
