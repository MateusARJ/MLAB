# Tasks: Estabilidade da transmissão em sala

Feature: `059-estabilidade-da-transmissao`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados; ADR 0014 aprovada
Status: READY

Regras:
- Backend: `go vet ./...` e `go test -race ./...` em `apps/backend`; `gofmt -l` vazio nos arquivos alterados. Sem Go
  local, os testes do backend rodam no CI do PR, e isso é registrado no converge.
- Front: `npm run test -w <app>` e `npm run lint` verdes nos apps tocados. Com Node 26 local, use
  `NODE_OPTIONS=--no-experimental-webstorage` (#188).
- Um commit atômico por task, com `Ref: T59xx`. Marcar `[x]` só depois dos checks.
- PR 1 = T5900 a T5905; correções da revisão do PR 1 = T5905a (#193); PR 2 = T5906 a T5912; T5913 só documentação,
  depois da validação em aula.

### T5900 — Contratos e espelho de requisitos
[x] T5900
Allowed Paths: `spec-kit/specs/059-estabilidade-da-transmissao/contracts/**`,
`spec-kit/specs/059-estabilidade-da-transmissao/tasks.md`,
`spec-kit/specs/001-screen-share-core/contracts/signaling.md`,
`spec-kit/specs/058-painel-de-diagnostico/contracts/ops-api.md`,
`docs/requirements/functionals/RF005-transmissao-webrtc-via-sfu-pion.md`,
`docs/requirements/functionals/RF025-monitoramento-de-conexao-e-ice-restart.md`,
`docs/requirements/non-functionals/RNF009-consumo-fixo-de-upload-do-professor.md`
Prohibited Paths: `apps/**`, `packages/**`, `spec-kit/docs/adrs/**`, `package.json`
Checks:
- [x] `signaling.md`: `publisher-renegotiate`, `quality-report` (campos e faixas de C-5910), `subscribe-request.ice_restart`
  e a nota de simulcast (`a=simulcast`, RIDs `f`/`h`/`q`) na oferta do professor; só adições.
- [x] `ops-api.md`: `layer` e `layer_reason` nas métricas por aluno.
- [x] Notas em RF005, RF025 e RNF009 conforme C-5907, apontando para a 059.

### T5901 — Diagnóstico de mídia no log
[x] T5901
Depends On: T5900
Allowed Paths: `apps/backend/internal/webrtc/sfu.go`, `apps/backend/internal/webrtc/pionlog.go`,
`apps/backend/internal/webrtc/pionlog_test.go`, `apps/backend/internal/webrtc/room.go`,
`apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`, `apps/desktop/src/renderer/hooks/publisherStats.ts`,
`apps/desktop/src/renderer/hooks/publisherStats.test.ts`, `apps/backend/go.mod` (só a promoção de
`github.com/pion/logging` v0.2.4 para direta)
Prohibited Paths: `apps/backend/internal/{signaling,room,auth,ops}/**`, `apps/desktop/src/main/**`, `apps/web/**`,
`packages/**`, `apps/backend/go.sum`
Checks:
- [x] RF-5901: `pionlog.go` grava Warn/Error dos escopos `pc`, `ice`, `dtls`, `srtp`, `sctp` com `[Pion]`; mensagem
  repetida sai no máximo uma vez a cada 10 s, com contador (teste com relógio falso).
- [x] RF-5902: estados de ICE e de conexão do publisher no log.
- [x] RF-5903: `formatSenderStats` testada (uma linha por rid, FPS, taxa, `limit`, `enc`, resolução); intervalo de
  10 s só com o estado `connected`; o timer é limpo em `stopPublishing`.
- [x] RNF-5904: nenhuma linha nova contém SDP, token ou chave de host.
- [x] `go.mod`: só `github.com/pion/logging v0.2.4` movida para o bloco direto; `go.sum` intacto.

### T5902 — Codec trocado e vigia do vídeo do professor (#187)
[x] T5902
Depends On: T5901
Allowed Paths: `apps/backend/internal/webrtc/room.go`, `apps/backend/internal/webrtc/sfu.go`,
`apps/backend/internal/webrtc/codec.go`, `apps/backend/internal/webrtc/*_test.go`,
`apps/backend/internal/signaling/{hub.go,message.go,handler.go}`, `apps/backend/internal/signaling/*_test.go`,
`apps/backend/cmd/server/main.go`, `apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`,
`apps/desktop/src/renderer/hooks/*.test.ts`, `packages/types/src/index.ts`
Prohibited Paths: `apps/backend/internal/{room,auth,ops}/**`, `apps/desktop/src/main/**`, `apps/web/**`,
`apps/backend/go.mod`
Checks:
- [x] RF-5904: `resolveTrackCodec` testada (vídeo com `audio/PCMU` → codec de vídeo negociado; áudio intacto);
  pacotes com PT de outro tipo descartados com log agregado.
- [x] RF-5905: o hub envia `publisher-renegotiate` 5 s depois do `connected` sem vídeo; no máximo 2 por publicação;
  zera com `stream-started`; não dispara com a transmissão pausada; ignora a mensagem vinda de cliente (testes no hub
  com SFU falsa e relógio controlado).
- [x] Desktop: `publisher-renegotiate` chama `startPublishing` com o stream atual e grava log (teste do hook).
- [x] `PublisherRenegotiatePayload` em `packages/types`.

### T5903 — Controle de keyframes
[x] T5903
Depends On: T5902
Allowed Paths: `apps/backend/internal/webrtc/room.go`, `apps/backend/internal/webrtc/*_test.go`,
`apps/backend/internal/signaling/hub.go`, `apps/backend/internal/signaling/*_test.go`,
`apps/web/src/hooks/useWebRTCSubscriber.ts`, `apps/web/src/hooks/useWebRTCSubscriber.test.ts`
Prohibited Paths: `apps/backend/internal/{room,auth,ops}/**`, `apps/desktop/**`, `apps/web/src/pages/**`,
`packages/**`
Checks:
- [x] RF-5908: sem keyframe periódico; um PLI por conexão de aluno estabelecida (a primeira vez que fica
  `connected`); os PLIs de ICE, de answer, de criação da oferta, do `onRegister` e do `onSubscribeRequest` do hub
  removidos; o PLI e o FIR vindos do aluno continuam; intervalo mínimo de 1 s com o pedido pendente
  agrupado (teste contando PLIs com várias entradas simultâneas).
- [x] RF-5909: `sendPLILocked` sem REMB.
- [x] Aluno: sem `request-keyframe` em `onconnectionstatechange`/`oniceconnectionstatechange` (teste do hook).
- [x] e2e A3/A10/A15 verdes localmente ou no CI.

### T5904 — Mídia do aluno resiste à queda da sinalização; reinício de ICE
[x] T5904
Depends On: T5903
Allowed Paths: `apps/web/src/hooks/useWebRTCSubscriber.ts`, `apps/web/src/hooks/useWebRTCSubscriber.test.ts`,
`apps/backend/internal/signaling/{hub.go,message.go}`, `apps/backend/internal/signaling/*_test.go`,
`apps/backend/internal/webrtc/{room.go,sfu.go,stats.go}`, `apps/backend/internal/webrtc/*_test.go`,
`packages/types/src/index.ts`, `apps/web/e2e/**`
Prohibited Paths: `apps/web/src/pages/**`, `apps/web/src/components/**`, `apps/backend/internal/{room,auth,ops}/**`,
`apps/desktop/**`
Checks:
- [x] RF-5906: WebSocket reconectado com a PC `connected` não recria a PC nem pede assinatura; candidatos seguem pelo
  `wsRef.current`; `stream-started` continua recriando (testes do hook com PC e WS falsos).
- [x] RF-5907: `disconnected` por 3 s ou `failed` → `subscribe-request {ice_restart:true}`; oferta aplicada na mesma
  PC; 10 s sem `connected` → recria; sem `pc.restartIce()`; no backend, `RestartSubscriberICE` com
  `OfferOptions{ICERestart:true}` na PC existente (teste em `room_test.go`).
- [x] C-5911: PC de aluno `failed`/`disconnected` por 30 s ou sem volta à sinalização em 30 s é fechada; a volta
  cancela (teste com relógio controlado).
- [x] e2e novo: derruba o WebSocket do aluno e confere que o vídeo continua tocando, sem novo `subscribe-request`.

### T5905 — Fechamento do PR 1 (medição, converge parcial, versão)
[x] T5905
Depends On: T5904
Allowed Paths: `spec-kit/specs/059-estabilidade-da-transmissao/**`, `package.json`, `package-lock.json`,
`apps/*/package.json`, `packages/*/package.json`
Prohibited Paths: `apps/**/src/**`, `apps/backend/internal/**`, `apps/backend/cmd/**`, `packages/**/src/**`, `.github/**`
Checks:
- [x] Loadtest 40 alunos em 30 e 60 FPS (`MLAB_LOADTEST_FPS`), lado a lado com a `main` na mesma máquina, com o
  resultado no `converge.md` (empate; a meta absoluta de RNF-5901 fica parcial, converge §2).
- [x] `npx playwright test --retries=0` em 10 rodadas, com o resultado no `converge.md`.
- [x] `converge.md` com o estado do bloco A, os desvios e a versão (MINOR).
- [x] `npm run bump -- minor` e `npm run version:check`; commit `chore(release): versao X.Y.Z`.

### T5905a — Correções da revisão do bloco A (#193)
[x] T5905a
Depends On: T5905
Allowed Paths: `apps/backend/internal/webrtc/{room.go,stats.go}`, `apps/backend/internal/webrtc/*_test.go`,
`apps/backend/internal/signaling/hub.go`, `apps/backend/internal/signaling/*_test.go`,
`spec-kit/specs/059-estabilidade-da-transmissao/{tasks.md,converge.md}`, `package.json`, `package-lock.json`,
`apps/*/package.json`, `packages/*/package.json`
Prohibited Paths: `apps/web/**`, `apps/desktop/**`, `packages/**/src/**`, `apps/backend/internal/{room,auth,ops}/**`,
`apps/backend/cmd/**`, `apps/backend/go.mod`, `apps/backend/go.sum`, `.github/**`
Checks:
- [x] C-5911: `closeSubscriberPC` confere e remove sob o mesmo `r.mu` e só fecha a PC capturada pelo temporizador;
  teste em que uma conexão nova do mesmo aluno não é fechada pelo temporizador da antiga.
- [x] C-5911 com a 058 (RF-5820): `closeSubscriber`, inclusive na remoção pelo painel, desarma `mediaDown` e
  `signalingGone` do aluno; `armMediaDown` arma para a conexão nova mesmo com entrada antiga; teste de remover pelo
  painel e entrar de novo.
- [x] RF-5905: o aviso de vídeo ausente recebido com a transmissão pausada fica pendente e é processado na retomada,
  exceto se `stream-started` chegou antes; o limite de 2 renegociações continua (testes no hub).
- [x] `go vet ./...` e `go test ./...` verdes; e2e do aluno sem regressão.
- [x] Resposta aos três apontamentos da revisão no #191 (o de `useWebRTCSubscriber.ts:280` segue o RF-5906).
- [x] `converge.md` com a correção e a versão; `npm run bump -- patch` (2.5.1) e `npm run version:check`; commit
  `chore(release): versao X.Y.Z`.

### T5906 — Simulcast: recepção na SFU
[x] T5906
Depends On: T5905
Allowed Paths: `apps/backend/internal/webrtc/{sfu.go,room.go}`, `apps/backend/internal/webrtc/*_test.go`
Prohibited Paths: `apps/backend/internal/{signaling,room,auth,ops}/**`, `apps/desktop/**`, `apps/web/**`, `packages/**`,
`apps/backend/go.mod`
Checks:
- [x] API do publisher com `ConfigureSimulcastExtensionHeaders`; API dos assinantes separada, com `cc`/GCC
  (`NoOpPacer`) e `ConfigureTWCCHeaderExtensionSender`; o estimador fica associado à PC certa mesmo com várias salas
  em paralelo (teste).
- [x] `OnTrack` por RID guarda as camadas; sem RID, vira `f` (o caso de hoje); `stream-started` na primeira camada de
  vídeo (teste com publisher Pion simulcast).

### T5907 — Encaminhador por aluno com troca em keyframe
[x] T5907
Depends On: T5906
Allowed Paths: `apps/backend/internal/webrtc/{layer.go,keyframe.go,room.go}`, `apps/backend/internal/webrtc/*_test.go`
Prohibited Paths: `apps/backend/internal/{signaling,room,auth,ops}/**`, `apps/desktop/**`, `apps/web/**`, `packages/**`
Checks:
- [x] `keyframe.go`: detecção VP8 e H.264 (IDR, STAP-A, FU-A) testada com vetores.
- [x] `layer.go`: seq e timestamp contínuos na troca; a troca só acontece no início de keyframe da camada-alvo;
  pacotes de outras camadas não são escritos; PLI só na SSRC-alvo, com limitador por camada (testes).
- [x] `createSubscriberOffer` usa a track do aluno; sem simulcast, o vídeo continua igual (testes atuais verdes).

### T5908 — Escolha da camada e `quality-report` no servidor
[x] T5908
Depends On: T5907
Allowed Paths: `apps/backend/internal/webrtc/{layerpolicy.go,room.go,stats.go,sfu.go}`,
`apps/backend/internal/webrtc/*_test.go`, `apps/backend/internal/signaling/{hub.go,message.go}`,
`apps/backend/internal/signaling/*_test.go`, `packages/types/src/index.ts`
Prohibited Paths: `apps/backend/internal/{room,auth,ops}/**`, `apps/desktop/**`, `apps/web/**`
Checks:
- [x] `decide` testada com todas as regras de C-5903, com a revisão de 2026-12-11 (descida por banda contra a taxa
  medida, perda, decodificação contra o FPS medido e congelamento; subida com 10 s/30 s e recuo até 120 s; camada
  indisponível; entrada em `h`).
- [x] Taxa e FPS por camada medidos na SFU, numa janela de 2 s (teste).
- [x] `quality-report`: só de aluno, só sobre si mesmo, 1/s, faixas de C-5910; inválido é descartado (testes no hub).
- [x] Log de cada troca com o motivo; RN-5901 (um aluno ruim não muda os outros) em teste com 3 alunos.
- [x] `QualityReportPayload` em `packages/types`.
- [x] Ajuste de C-5903 de 2026-12-12: banda baixa só conta com a estimativa sem subir, e a descida por banda só
  depois de 3 avaliações seguidas; um evento isolado de sobrecarga do GCC não derruba o aluno (teste).

### T5909 — Professor publica 3 camadas
[x] T5909
Depends On: T5908
Allowed Paths: `apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`, `apps/desktop/src/renderer/hooks/publisherStats.ts`,
`apps/desktop/src/renderer/hooks/*.test.ts`, `apps/web/e2e/**`
Prohibited Paths: `apps/desktop/src/main/**`, `apps/desktop/src/renderer/hooks/useScreenCapture.ts`,
`apps/desktop/src/renderer/pages/**`, `apps/backend/**`, `apps/web/src/**`
Checks:
- [x] `sendEncodings` `q`/`h`/`f` de C-5901 nos perfis de 30 e 60 FPS; a camada `f` idêntica à de hoje (teste).
- [x] `enforceHighBitrateSDP(simulcast)` sem `min`/`max`/`max-fr`, com `b=AS`/`TIAS` somados; sem simulcast, igual a
  hoje (testes atuais verdes).
- [x] Fallback para uma camada se `addTransceiver` falhar; fallback de CPU de C-5902 (teste com amostras falsas).
- [x] Troca de fonte e mudança 30/60 reaplicam as 3 encodings.
- [x] Publisher do e2e (`apps/web/e2e/fixtures.ts`) publica simulcast.

### T5910 — Aluno envia `quality-report`
[x] T5910
Depends On: T5909
Allowed Paths: `apps/web/src/hooks/useWebRTCSubscriber.ts`, `apps/web/src/hooks/qualityReport.ts`,
`apps/web/src/hooks/*.test.ts`
Prohibited Paths: `apps/web/src/pages/**`, `apps/web/src/components/**`, `apps/web/src/ops/**`, `apps/backend/**`,
`apps/desktop/**`
Checks:
- [x] `buildQualityReport` testada (campos de RF-5913 a partir de `inbound-rtp`); envio a cada 2 s só com a PC
  `connected`, pelo `wsRef.current`; o timer é limpo ao sair.

### T5911 — Camada no painel de diagnóstico
[x] T5911
Depends On: T5910
Allowed Paths: `apps/backend/internal/webrtc/stats.go`, `apps/backend/internal/webrtc/stats_test.go`,
`apps/backend/internal/ops/service.go`, `apps/backend/internal/ops/service_test.go`, `apps/web/src/ops/RoomView.tsx`,
`apps/web/src/ops/ops.test.tsx`, `packages/types/src/index.ts`
Prohibited Paths: `apps/backend/internal/ops/{handler,credentials,setup_token}.go`, `apps/web/src/pages/**`,
`apps/desktop/**`
Checks:
- [x] RF-5914: `layer` e `layer_reason` na API e na tabela de alunos do painel (testes).

### T5912 — Fechamento do PR 2 (medição, converge, versão)
[x] T5912
Depends On: T5911
Allowed Paths: `spec-kit/specs/059-estabilidade-da-transmissao/**`, `apps/backend/internal/webrtc/loadtest_test.go`,
`package.json`, `package-lock.json`, `apps/*/package.json`, `packages/*/package.json`
Prohibited Paths: `apps/**/src/**`, `apps/backend/internal/{signaling,room,auth,ops}/**`, `apps/backend/cmd/**`,
`packages/**/src/**`, `.github/**`
Checks:
- [x] Loadtest com publisher simulcast, 40 alunos, 30 e 60 FPS, dentro de RNF-5901, mais o cenário de 25% dos alunos
  com perda/banda limitada: os limitados descem em ≤ 2 s (RNF-5903) e os outros ficam em `f`.
- [x] `npx playwright test --retries=0` em 10 rodadas.
- [x] `converge.md` completo, com o roteiro da validação em aula (spec §11) pendente para o responsável.
- [x] `npm run bump -- minor` e `npm run version:check`; commit `chore(release): versao X.Y.Z`.

### T5913 — Medição VP8 × H.264 e ADR 0015 proposta
[ ] T5913
Depends On: T5912 e a validação em aula
Allowed Paths: `spec-kit/docs/adrs/0015-*.md`, `spec-kit/specs/059-estabilidade-da-transmissao/**`
Prohibited Paths: `apps/**`, `packages/**`, `package.json`, `.github/**`
Checks:
- [ ] RF-5915: medição no cenário de C-5908 (CPU e FPS enviado no professor; FPS decodificado, descartes e
  `powerEfficientDecoder` em 2 a 3 PCs de aluno), registrada na ADR 0015 com `Status: PROPOSED`.

## Definition of Done da feature

- [ ] Todos os testes/checks passaram
- [ ] Scope Lock respeitado
- [ ] Contratos sincronizados
- [ ] Analyze pós-tasks = PASS
- [ ] Convergência registrada
