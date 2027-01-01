# Analyze: Estabilidade da transmissão em sala

Feature: `059-estabilidade-da-transmissao`
Mode: READ-ONLY
Status: PASS

## Entradas

- `spec.md`, `clarify.md` (C-5901 a C-5911), `plan.md`, `tasks.md` (T5900 a T5913), `checklists/requirements.md`
- `spec-kit/.specify/memory/constitution.md`, ADR 0014
- contratos citados: `001-screen-share-core/contracts/signaling.md`, `058-painel-de-diagnostico/contracts/ops-api.md`

## 1. Inconsistências

- Nenhuma em aberto. Corrigidas durante a análise:
  - a numeração do plan (a mídia do aluno é a T5904; T5905 e T5912 fecham cada PR; a T5913 é o codec);
  - a ligação do callback do vigia em `cmd/server/main.go` (incluída no Scope Lock e na T5902);
  - a contagem de publicações das aulas na ADR 0014 (6 de 6, filtrando só as datas das aulas).

## 2. Requisitos sem cobertura

| Requisito | Task |
|---|---|
| RF-5901, RF-5902, RF-5903 | T5901 |
| RF-5904, RF-5905 | T5902 |
| RF-5906, RF-5907 | T5904 |
| RF-5908, RF-5909 | T5903 |
| RF-5910 | T5909 |
| RF-5911 | T5906, T5907 |
| RF-5912 | T5908 |
| RF-5913 | T5910 (cliente), T5908 (servidor) |
| RF-5914 | T5911 |
| RF-5915 | T5913 |
| RNF-5901 | T5905, T5912 (loadtest), T5909 (camada `f` idêntica) |
| RNF-5902 | T5909 (fallback de CPU), T5913 (medição) |
| RNF-5903 | T5907, T5912 |
| RNF-5904 | T5901 |
| RNF-5905 | Scope Lock (`go.mod` proibido); T5906 |
| RNF-5906 | T5906–T5908 (estado no `Room`, descartado no `close`) |
| RNF-5907 | T5902, T5908 |
| RN-5901 | T5908 |
| RN-5902 | T5902 |
| RN-5903 | T5907 (sem simulcast, igual a hoje) |
| C-5907 (espelho) | T5900 |
| C-5911 | T5904 |

Todos os requisitos têm cobertura. A validação em aula (spec §11) depende do responsável e fica registrada no
converge.

## 3. Contratos sem consumidor/produtor

| Contrato | Produtor | Consumidor |
|---|---|---|
| `publisher-renegotiate` | hub (T5902) | `useWebRTCPublisher` (T5902) |
| `subscribe-request.ice_restart` | `useWebRTCSubscriber` (T5904) | hub + `RestartSubscriberICE` (T5904) |
| `quality-report` | `useWebRTCSubscriber` (T5910) | hub + `layerpolicy` (T5908) |
| oferta com `a=simulcast` | `useWebRTCPublisher` (T5909) | SFU (T5906) |
| `layer`/`layer_reason` | `stats.go`/`ops/service.go` (T5911) | `RoomView.tsx` (T5911) |

A ordem T5908 (servidor) → T5910 (cliente) é segura: o servidor ignora a falta de relatório, e o cliente antigo não o
envia.

## 4. Tarefas fora do Scope Lock

- Nenhuma. Toda Allowed Path de task está dentro das Allowed Paths do plan. `useScreenCapture.ts`,
  `apps/desktop/src/main/**`, `room/**`, `auth/**` e `go.sum` estão proibidos em todas as tasks. O `go.mod` só pode
  mudar na T5901, para tornar direta a `pion/logging` que já estava como indireta (revalidado em 2026-12-11).

## 5. Riscos de segurança/performance

- A CPU do professor com 3 camadas (RNF-5902) é o maior risco de regressão. Mitigação: fallback automático de C-5902,
  medido pelas amostras da T5901; o gate entra no converge da T5912 e na T5913.
- A remoção do keyframe periódico (C-5906) depende de o aluno pedir PLI ao perder a imagem; o Chrome faz isso, e o
  e2e cobre. É reversível na própria T5903 se o e2e piorar.
- O GCC no Wi-Fi pode descer alunos bons; a histerese de C-5903 e o cenário de loadtest com alunos bons e limitados
  cobrem isso.
- O `quality-report` vem do navegador: validado no servidor (C-5910), e afeta só o próprio aluno (RN-5901).
- O pacer `NoOp` evita latência extra no encaminhamento (Decision Log).

## 6. Duplicações ou conflitos

- RNF009 (upload fixo de 3–6 Mbps) × simulcast: resolvido em C-5907. O envio à SFU é local; o espelho ganha uma
  nota.
- RF025 (ICE restart pelo cliente) × código atual (`restartIce()` sem efeito): a 059 implementa o que o RF025 já
  descrevia (RF-5907).
- Sem conflito com a constitution. O Princípio III fica preservado pela ADR 0014.

## 6a. Revalidação depois do merge do PR 1 (2026-12-11)

- A T5905a (#193) corrige três defeitos do bloco A dentro do escopo já aprovado: C-5911 (limpeza da mídia do aluno,
  incluindo o caminho de remoção pelo painel da 058, RF-5820) e RF-5905 (vigia com a transmissão pausada). Não cria
  requisito, contrato nem dependência; os paths dela estão dentro das Allowed Paths do plan.
- O apontamento sobre ICE `failed` com o WebSocket caído não muda nada: o RF-5906 manda recriar a conexão `failed`.

## 6b. Revalidação da revisão de C-5903 (2026-12-11, antes da T5908)

- O responsável aprovou a troca do limiar de banda pela taxa medida da camada e da subida com limiar de banda pela
  subida por tempo com recuo. Motivo: o GCC sem sondagem não chega a 1,3 × a taxa da camada de cima, e os alunos com
  rede boa ficariam em 720p (RNF-5901).
- Impacto: só T5908 (`layerpolicy.go` e a medição por camada em `room.go`, dentro dos paths dela). RF-5912
  continua valendo, porque remete a C-5903. O contrato `ops-api.md` não muda (mesmos motivos). Sem dependência nova.
- Na mesma revisão: o limite de 10 FPS vale também para o congelamento, e o GCC começa em 8 Mbps (plan §3.5). Os
  dois evitam que alunos com rede boa desçam por engano (tela parada; estimativa ainda subindo).
- Pelo mesmo motivo, o FPS enviado do fallback de C-5902 só conta com a captura entregando quadros; impacto só na
  T5909 (`publisherStats.ts`, dentro dos paths dela).
- Ajuste de 2026-12-12 (medição da T5912): a banda baixa só conta com a estimativa sem subir, e a descida por banda
  exige 3 avaliações seguidas, porque um único evento de sobrecarga do GCC derrubava alunos com rede boa. Impacto só em `layerpolicy.go` e no teste dela (paths da T5908);
  RF-5912, RNF-5903 (os limitados descem por perda em 2 avaliações) e o contrato `ops-api.md` não mudam. Sem
  dependência nova. Resultado continua PASS.
- Ajuste de 2027-01-01 (#205): a ADR proposta do codec passa de 0015 para 0018, porque a 0015 e a 0016 já foram usadas
  e a 0017 está prevista para a qualidade do simulcast (064). Só muda a referência em spec, clarify, plan, tasks,
  checklist, converge e na ADR 0014; requisitos e escopo são os mesmos. Resultado continua PASS.

## 7. Resultado

- [ ] FAIL — corrigir upstream antes de implementar.
- [x] PASS — não foram encontrados bloqueadores. Próxima execução: T5900.
