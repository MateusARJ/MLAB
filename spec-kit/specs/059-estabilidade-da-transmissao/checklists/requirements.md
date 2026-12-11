# Checklist de Requisitos: Estabilidade da transmissão em sala

Feature: `059-estabilidade-da-transmissao`
Status: APPROVED

## Completude

- [x] Cada requisito (RF-5901 a RF-5915, RNF-5901 a RNF-5907, RN-5901 a RN-5903) tem task (ver `analyze.md` §2).
- [x] As ambiguidades estão fechadas (C-5901 a C-5911) e aprovadas pelo responsável em 2026-12-11: perfis das camadas,
  fallback de CPU, regras de camada, vigia, reinício de ICE, keyframes, RNF009, cenário de referência, entrega,
  validação do relatório e conexões abandonadas.
- [x] A evidência está registrada: logs das aulas de 04/12 e 10/12 (`mlab-backend.log`, `mlab-main.log`) e o
  `webrtc_internals_dump.txt` de um aluno, analisados na ADR 0014 e no plan §1. Também foram lidos
  `webrtc/{room,sfu}.go`, `signaling/{hub,client,handler,message}.go`, `room/handler.go` (`ice_servers`),
  `useWebRTCPublisher.ts`, `useScreenCapture.ts`, `useWebRTCSubscriber.ts`, `apps/web/e2e/fixtures.ts`, e o código do
  Pion v3.3.0 e do `pion/interceptor` v0.1.29 no cache de módulos (`startReceiver`, `checkAndUpdateTrack`,
  `getCodecByPayload`, `pkg/cc`, `pkg/gcc`).
- [x] Estados e erros estão tabelados (spec §8), e os edge cases também (spec §9): captura menor, menos camadas,
  troca de fonte, pausa, celular, entradas simultâneas, sessão única.

## Coerência

- [x] A ADR 0014 está aprovada; a topologia continua com uma upstream e encaminhamento sem reencode (Princípio III).
- [x] A camada `f` é idêntica à de hoje (RF-5910, RNF-5901): nenhuma regressão para aluno com boa rede.
- [x] Os contratos só recebem adições (eventos novos, campo opcional, nota de simulcast); nenhum fluxo existente
  muda de formato.
- [x] RNF009 e RF005 foram conciliados em C-5907 (o envio à SFU é local; continua uma track de vídeo).
- [x] O codec não muda nesta feature; a ADR 0015 fica só como proposta (RF-5915).
- [x] Sem dependência nova (RNF-5905): `pion/interceptor` já é direta; `pion/logging` v0.2.4 já está no `go.mod` e só
  passa de indireta a direta (T5901).
- [x] Os IDs `59xx` não colidem: a busca por `RF-59`, `RNF-59`, `RN-59`, `C-59`, `T59` em `spec-kit/` e `docs/` só
  acha esta feature.

## Segurança

- [x] Papéis: só o aluno envia `quality-report`, e sobre si mesmo; só o servidor envia `publisher-renegotiate`
  (RNF-5907, plan §6).
- [x] Valores do navegador são validados e limitados no servidor (C-5910).
- [x] Os logs novos não contêm SDP, token, chave de host nem IP de terceiros (RNF-5904).

## Performance

- [x] As métricas estão definidas: FPS recebido, p95 de encaminhamento, CPU e FPS enviado no professor, tempo de
  troca, quedas e congelamentos (plan §7).
- [x] O método de medição está definido: loadtest em 30 e 60 FPS com perda simulada, e2e em 10 rodadas, amostras de
  envio e `quality-report`, e uma aula real no cenário de C-5908.
- [x] As metas estão tratadas como metas, a declarar só com medição (spec §11, Princípio IV).

## Controle de escopo

- [x] O Scope Lock está completo (IN, OUT, Allowed, Prohibited, Dependencies, Non-Goals).
- [x] As tasks T5900 a T5913 têm Allowed Paths e Prohibited Paths.

## Viabilidade

- [x] O Pion v3.3.0 expõe `ConfigureSimulcastExtensionHeaders`, `ConfigureTWCCHeaderExtensionSender`,
  `TrackRemote.RID()` e `OfferOptions.ICERestart`; o `pion/interceptor` v0.1.29 tem `cc.NewInterceptor`,
  `gcc.NewSendSideBWE`, `SendSideBWEPacer` e `NewNoOpPacer`.
- [x] O hub já é testado com uma SFU falsa, e o loadtest já sobe 40 assinantes com `MLAB_LOADTEST_FPS`.
- [x] O Electron 31 (Chromium 126) aceita `sendEncodings` com `rid` e `scaleResolutionDownBy` em `addTransceiver`.

## Resultado

- [x] APPROVED
- [ ] NEEDS CHANGES
