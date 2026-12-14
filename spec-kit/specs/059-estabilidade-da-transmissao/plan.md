# Plan: Estabilidade da transmissão em sala

Feature: `059-estabilidade-da-transmissao`
Status: APPROVED
Spec: `./spec.md`
Clarify: `./clarify.md`
ADR: `spec-kit/docs/adrs/0014-simulcast-e-camada-por-aluno.md`

## 1. Summary

O plano tem dois blocos, entregues em dois PRs (C-5909).

- **Bloco A** (T5901–T5905, PR 1), sem mudar a qualidade enviada:
  - diagnóstico no log;
  - correção do codec trocado e vigia do vídeo do professor (#187);
  - mídia do aluno que sobrevive à queda da sinalização, com reinício de ICE de verdade;
  - fim das rajadas de keyframe.
- **Bloco B** (T5906–T5912, PR 2), simulcast com 3 camadas no professor, mais:
  - encaminhador por aluno na SFU, com reescrita de SSRC/seq/timestamp e troca em keyframe;
  - escolha de camada por GCC, RR e `quality-report`;
  - camada exibida no painel.

T5905 e T5912 fecham cada PR (medição, converge e versão). Depois vem a medição VP8 × H.264 com a ADR 0015 proposta
(T5913, só documentação).

Evidência que guia o plano: logs das aulas de 04/12 e 10/12 e o `webrtc-internals` de um aluno (spec §1, ADR 0014):

| Achado | Onde no código | Tarefa |
|---|---|---|
| Keyframe de 1080p para todos a cada 10 s, mais de 3 a 6 PLIs por entrada | `room.go` `startLivenessKeyFrameTicker`, `OnConnectionStateChange`/`OnICEConnectionStateChange`/`handleSubscriberAnswer`; `useWebRTCSubscriber` `requestKeyframeImmediate` ×3 | T5903 |
| REMB fixo de 8 Mbps a cada PLI | `room.go` `sendPLILocked` | T5903 |
| Queda do WebSocket fecha a mídia do aluno | `useWebRTCSubscriber` `ws.onopen → setupPeerConnectionAndSubscribe` (fecha `pcRef`) | T5904 |
| `restartIce()` do aluno sem efeito (o aluno só responde ofertas) | `useWebRTCSubscriber` `oniceconnectionstatechange` | T5904 |
| Encoder do professor nunca reduz (BWE só vê o loopback) e tem piso de 4,5 Mbps | `useWebRTCPublisher` `enforceHighBitrateSDP` | T5909 |
| Uma track de vídeo para todos os alunos | `room.go` `videoTrack` + `createSubscriberOffer` | T5906–T5908 |
| Codec decidido pelo PT do 1º pacote, sem logs do Pion | Pion `track_remote.checkAndUpdateTrack`; `sfu.go` sem `LoggerFactory` | T5901, T5902 |

## 2. Technical Context

| Item | Decisão |
|---|---|
| Linguagem | Go 1.x (backend), TypeScript (desktop Electron 31, web React/Vite) |
| Transporte | WebSocket de sinalização existente; WebRTC via Pion `webrtc/v3` v3.3.0 |
| SFU | Pion, encaminhamento sem reencode (Princípio III, ADR 0014) |
| Estimativa de banda | `github.com/pion/interceptor` v0.1.29: `pkg/cc` + `pkg/gcc` com `NoOpPacer` (sem fila extra no encaminhamento) |
| Persistência | em memória (ADR 0005) |
| Testes | Go unit (`go test -race`), vitest (desktop/web), Playwright e2e, loadtest `-tags loadtest` |

## 3. Architecture

### 3.1 Diagnóstico (T5901)

- `sfu.go`: `settingEngine.LoggerFactory` = fábrica própria (`webrtc/pionlog.go`) que grava Warn/Error dos escopos
  `pc`, `ice`, `dtls`, `srtp` e `sctp` no `log` padrão com o prefixo `[Pion]`. Há deduplicação: a mesma mensagem só
  sai uma vez a cada 10 s, com o contador de repetições (RNF-5904).
- `room.go` `handlePublisherOffer`: `OnICEConnectionStateChange` e `OnConnectionStateChange` do publisher com log
  `[SFU] Publisher <id> ...`.
- `useWebRTCPublisher.ts`: `setInterval` de 10 s enquanto `connected`, `getStats()` → `outbound-rtp` com
  `kind=video`, uma linha por `rid` (ou uma só, sem simulcast): `[WebRTC Publisher] envio rid=f 1920x1080 59fps
  5,8Mbps limit=none enc=libvpx`. A função pura `formatSenderStats` fica em `publisherStats.ts`, para teste.

### 3.2 Codec trocado e vigia do vídeo (T5902)

- `room.go` `OnTrack`: nova função pura `resolveTrackCodec(kind, codec, negotiated []RTPCodecParameters)`. Se o
  MimeType não tiver o prefixo do kind (`video/` ou `audio/`), usa o primeiro codec negociado do kind
  (`receiver.GetParameters().Codecs`). No laço de leitura, um pacote com PT fora dos codecs do kind é descartado,
  com log agregado. Teste unitário com codecs de exemplo.
- Vigia: o `Room` registra `publisherConnectedAt` (no `OnConnectionStateChange` = connected do publisher) e
  `videoArrived`. Um `time.AfterFunc(5 s)` por publicação chama `onVideoMissing(roomID)`, callback novo ligado em
  `cmd/server/main.go` como o `SetOnTrackReady` (`sfuService.SetOnVideoMissing` → `sigHandler.OnVideoMissing`). No `signaling`, o hub recebe o evento pelo canal interno de `run()` (como o `stream-started`).
  Se o status for `publishing`, não estiver pausado e `renegotiations < 2`, envia `publisher-renegotiate
  {attempt, reason:"no-video"}` ao publisher e incrementa o contador; o contador zera em `onStreamStarted`.
- Desktop: em `useWebRTCPublisher`, `msg.type === 'publisher-renegotiate'` chama `startPublishing(streamRef.current)`
  com log `[WebRTC Publisher] renegociação pedida pelo servidor (tentativa N)`.

### 3.3 Keyframes (T5903)

- Remover `startLivenessKeyFrameTicker`.
- O PLI de entrada fica só no `OnConnectionStateChange(connected)` do assinante, uma vez por conexão: uma flag por
  PeerConnection. Saem os PLIs do `OnICEConnectionStateChange`, do `handleSubscriberAnswer` e o
  `requestKeyFrameLocked` de `createSubscriberOffer`, e também os do hub: o de `onRegister` (a cada entrada ou
  reentrada de aluno pela sinalização, 247 em 10/12) e o de `onSubscribeRequest` (depois de cada oferta). O PLI por
  RTCP do aluno (`PictureLossIndication`/`FIR`), o `request-keyframe` limitado, a retomada da pausa e o
  `stream-started` continuam. Uma conexão que volta de `disconnected` para `connected` não pede keyframe: se perdeu
  imagem, o navegador do aluno manda PLI.
- Intervalo mínimo de 1 s, com o pedido pendente agrupado (C-5906). No bloco B, o limitador passa a ser por camada.
- `sendPLILocked` passa a enviar só o PLI, sem o REMB de 8 Mbps.
- Aluno: `requestKeyframeImmediate` não é mais chamado em `onconnectionstatechange`/`oniceconnectionstatechange`.
  O `request-keyframe` do hub continua para quem já usa (desktop após troca de fonte; congelamento no aluno, se
  existir).

### 3.4 Mídia do aluno e reinício de ICE (T5904)

- Web (`useWebRTCSubscriber.ts`):
  - em `ws.onopen`, só chama `setupPeerConnectionAndSubscribe` se `pcRef.current` for nulo ou estiver
    `failed`/`closed`;
  - os handlers da PC (candidatos, `request-keyframe`, `quality-report`) usam `wsRef.current`, e não o `targetWs`
    capturado, para seguirem a sinalização nova;
  - o `stream-started` continua recriando a PC (transmissão nova).
  - Reinício de ICE: `disconnected` arma um timer de 3 s; `failed` dispara na hora. O aluno envia `subscribe-request
    {ice_restart:true}` e arma um timer de 10 s. Na `offer` recebida, aplica `setRemoteDescription` + `answer` na
    **mesma** PC. Ao expirar sem `connected`, recria como hoje. Sai a chamada a `pc.restartIce()`.
- Backend:
  - `hub.onSubscribeRequest` lê `ice_restart` e chama `sfu.RestartSubscriberICE(roomID, subscriberID)` (método novo
    da interface `SFU`), que faz `pc.CreateOffer(&OfferOptions{ICERestart:true})` na PC existente e devolve o SDP
    pelo mesmo `offer`. Sem PC existente, cai no `CreateSubscriberOffer` normal.
  - Conexão abandonada (C-5911): `OnConnectionStateChange` com `failed`/`disconnected` arma 30 s; volta para
    `connected` cancela; ao expirar, `closeSubscriber`. No `onUnregister` do aluno, o hub chama
    `sfu.ScheduleSubscriberCleanup(roomID, id, 30s)`, e o re-registro cancela.

### 3.5 Simulcast — recepção (T5906)

- `sfu.go`: API do publisher com `webrtc.ConfigureSimulcastExtensionHeaders(mediaEngine)`, e uma **API separada para
  os assinantes** com o interceptor `cc` (GCC, `NoOpPacer`, inicial 8 Mbps, mínimo 150 kbps, máximo 8 Mbps; o
  inicial no máximo é da revisão de C-5903: o GCC só cai com congestionamento de verdade, e a subida lenta a partir
  de 2,5 Mbps faria o aluno recém-chegado a `f` descer por banda) e
  `ConfigureTWCCHeaderExtensionSender`. O `OnNewPeerConnection` do `cc` entrega o estimador por canal;
  `createSubscriberOffer` cria a PC sob um mutex global da SFU e lê o estimador do canal logo depois do
  `NewPeerConnection`, para associar o estimador à PC certa.
- `room.go`:
  - `OnTrack` do publisher passa a ter `remoteTrack.RID()`. As tracks de vídeo vão para `r.layers[rid]`; sem RID, o
    caso de hoje, ficam em `r.layers[""]`, tratado como `f`;
  - o `stream-started` dispara na primeira camada de vídeo, como hoje;
  - o publisher continua com uma PC; o áudio não muda;
  - para cada camada, uma goroutine lê os pacotes e distribui aos encaminhadores dos alunos daquela camada.

### 3.6 Simulcast — encaminhador por aluno (T5907)

- Arquivo novo `webrtc/layer.go`, com `subscriberVideo` por aluno:
  - uma `TrackLocalStaticRTP` própria do aluno (codec da camada `f`);
  - camada atual e camada-alvo;
  - estado de reescrita: `seqOffset`, `tsOffset`, último seq e ts escritos;
  - `writeFrom(rid, pkt)`: se `rid == alvo != atual` e o pacote é início de keyframe, troca a camada atual e
    recalcula os offsets (seq contínuo = último + 1; ts = último + 1 frame em 90 kHz pelo FPS da camada); escreve só
    pacotes da camada atual.
- Detecção de keyframe: VP8 lendo o descritor (bit S, PID 0 e bit P = 0 do header do frame); H.264 por NAL 5 ou
  STAP-A/FU-A com IDR, já para a ADR 0015. Funções puras em `keyframe.go` com testes de vetores.
- Ao trocar o alvo, PLI só na SSRC da camada-alvo (limitador por camada, C-5906).
- `createSubscriberOffer`: em vez de `r.videoTrack`, cria o `subscriberVideo` do aluno (entrando em `h` ou na camada
  disponível mais próxima) e faz `AddTrack` da track dele. O `trackGen` continua mudando quando o áudio aparece.
- Sem simulcast (`layers[""]`): o comportamento é o de hoje, com o aluno preso na única camada (RN-5903).

### 3.7 Escolha da camada (T5908)

- `webrtc/layerpolicy.go`: função pura `decide(state, inputs, now) (target, reason)` com as regras de C-5903
  (revisão de 2026-12-11: taxa e FPS medidos, subida por tempo com recuo).
  - Entradas: `gccBitrate` (do estimador do aluno), `fractionLost` do último RR (já em `stats.go`
    `recordReceiverReport`), último `quality-report` e camadas disponíveis com a taxa e o FPS medidos na SFU, numa
    janela de 2 s, pelos pacotes que chegam do professor.
  - Um ticker de 2 s por sala avalia todos os alunos sem bloquear o encaminhamento.
- `quality-report`: o hub valida (C-5910) e repassa via `sfu.RecordQualityReport(roomID, subscriberID, report)`.
- Log de cada troca: `[SFU] Aluno <id> camada h→f (stable)`.

### 3.8 Professor publica 3 camadas (T5909)

- `useWebRTCPublisher.ts`:
  - troca `pc.addTrack(videoTrack)` por `pc.addTransceiver(videoTrack, { direction:'sendonly', streams:[stream],
    sendEncodings })` com `q`, `h` e `f` (rid, `scaleResolutionDownBy`, `maxBitrate`, `maxFramerate`) de C-5901;
  - o áudio continua com `addTrack`;
  - se `addTransceiver` com `sendEncodings` lançar erro, ou o `getParameters()` devolver uma encoding só, segue com
    uma camada, como hoje;
  - `applyVideoSenderParameters` aplica os parâmetros por rid, preservando `active`;
  - `enforceHighBitrateSDP` ganha o parâmetro `simulcast` e, com ele, não grava `min`/`max`/`max-fr`. `b=AS`/`TIAS`
    recebe a soma das camadas.
- Fallback de CPU (C-5902) em cima das amostras de 3.1: 3 amostras seguidas com `limit=cpu` ou FPS < 90% na `f`
  desativam a `h` via `setParameters`.
- A troca de fonte (`replaceTrack`) e a mudança 30/60 reaplicam os parâmetros às 3 encodings.

### 3.9 Aluno envia `quality-report` (T5910)

- `useWebRTCSubscriber.ts`: a cada 2 s com a PC `connected`, `getStats()` → `inbound-rtp` com `kind=video` →
  `{fps, frames_received, frames_decoded, frames_dropped, freeze_count, packets_lost, packets_received, width,
  height}` via `wsRef.current`. A função pura `buildQualityReport` fica em `qualityReport.ts`.

### 3.10 Painel (T5911)

- `stats.go`: `subscriberMetrics` ganha `Layer` e `LayerReason`; `ops/service.go` repassa; `RoomView.tsx` mostra
  na tabela de alunos.

## 4. Data Model

Só em memória, por sala, no `Room`:

- `layers map[string]*publisherLayer` (`TrackRemote`, SSRC, último keyframe, `lastPLI`);
- `subscribers map[string]*subscriberState` (PC, `subscriberVideo`, estimador, último RR e último
  `quality-report`, histerese);
- `publisherConnectedAt`, `videoArrived`, `renegotiations` (no hub).

Tudo é descartado em `room.close()` (RNF-5906).

## 5. Contracts

Precisam existir antes do código (Princípio V), na T5900:

- `001-screen-share-core/contracts/signaling.md`: `publisher-renegotiate`, `quality-report`, `subscribe-request.ice_restart`
  e a nota de simulcast na oferta do professor;
- `058-painel-de-diagnostico/contracts/ops-api.md`: `layer` e `layer_reason`;
- `packages/types/src/index.ts`: `PublisherRenegotiatePayload` (T5902), `SubscribeRequestPayload.ice_restart?` (T5904),
  `QualityReportPayload` (T5908) e `layer`/`layer_reason` nas métricas do painel (T5911).

## 6. Security

- `quality-report`: só aceito do papel `aluno` e aplicado ao `participantID` da conexão; o payload nunca indica de
  quem é. Faixas e taxa de C-5910; inválido é descartado.
- `publisher-renegotiate`: só o servidor envia, e só ao `publisherID` atual; o hub ignora essa mensagem vinda de
  cliente.
- `subscribe-request.ice_restart`: só refaz a PC do próprio aluno; reaproveita a autorização atual do
  `subscribe-request`.
- Logs: sem SDP completo, tokens, chave de host ou IP de outro participante (RNF-5904). A `formatWindowLog` (058) já
  mascara `token=`.

## 7. Performance and Observability

| Métrica | Método | Meta |
|---|---|---|
| FPS recebido na camada `f` (aluno bom) | loadtest + `quality-report` na aula | ≥ 58 (60 FPS) / ≥ 29 (30 FPS) |
| Encaminhamento p95 | loadtest 40 alunos, 30 e 60 FPS | ≤ 110% da 058 (7,58 / 17,35 ms) |
| CPU do professor | `[WebRTC Publisher] envio` (`limit=cpu`) + FPS enviado da `f` | RNF-5902 |
| Tempo de troca de camada | loadtest com perda simulada | ≤ 2 s |
| Quedas de aluno / congelamentos | logs da aula real | spec §11 |
| Keyframes por minuto | contador de PLI no log do loadtest | ≤ entradas + trocas + PLIs dos alunos (sem periódicos) |

## 8. Dependencies

- Já presentes e aprovadas: `github.com/pion/webrtc/v3` v3.3.0, `github.com/pion/interceptor` v0.1.29 (`pkg/cc`,
  `pkg/gcc`, `pkg/twcc` passam a ser importados diretamente), `github.com/pion/rtp`, `github.com/pion/rtcp`.
- `github.com/pion/logging` v0.2.4: já está no `go.mod` como indireta (vem do Pion) e passa a ser direta, porque
  `SettingEngine.LoggerFactory` exige o tipo `logging.LeveledLogger` (T5901). Mesma versão; não é dependência nova.
- Nenhuma dependência npm nova.

## 9. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| CPU do professor com 3 encoders VP8 a 60 FPS | FPS da `f` cai (regressão) | gate RNF-5902; fallback automático de C-5902; medição na T5912 |
| GCC subestima no Wi-Fi e desce alunos bons | queda de qualidade | histerese de C-5903; banda comparada à taxa medida; subida por tempo com recuo, sem limiar de banda (revisão de C-5903); loadtest com perfis bons |
| Reescrita de timestamp errada | travadas ou saltos no aluno | troca só em keyframe; testes de vetores; e2e com troca forçada |
| Chrome entrega menos camadas (resolução ou CPU) | alvo indisponível | o encaminhador usa a camada disponível mais próxima (`unavailable`) |
| Associar o estimador à PC errada | camada errada | criação sob mutex global com canal; teste com várias salas em paralelo |
| Mídia mantida com a sinalização nova (handlers no WS antigo) | candidatos perdidos | handlers usam `wsRef.current`; teste do hook |
| Remover o keyframe periódico | aluno sem keyframe após perda grande | PLI do próprio aluno via RTCP continua; NACK ativo; e2e |

## 9a. Impacto de versão previsto

MINOR em cada PR (`docs/versionamento.md` §2): capacidade nova (reconexão de mídia, simulcast e camada por aluno) e
adições compatíveis em contrato (eventos e campos novos, sem remover nada). Sem MAJOR.

## Scope Lock

### IN

- Diagnóstico de mídia no log (backend e app do professor).
- Correção do codec trocado e vigia do vídeo do professor com `publisher-renegotiate`.
- Mídia do aluno mantida na queda da sinalização; reinício de ICE pelo servidor; limpeza de conexões abandonadas.
- Controle de keyframes e remoção do REMB fixo.
- Simulcast no professor, encaminhador e escolha de camada por aluno na SFU, `quality-report` do aluno.
- Camada no painel de diagnóstico.
- Medição VP8 × H.264 e ADR 0015 proposta (T5913).
- Contratos, tipos e espelho de requisitos correspondentes.

### OUT

- Troca do codec padrão (depende da ADR 0015 aprovada).
- SVC, transcodificação, TURN, mudança de topologia.
- Mudança na captura de tela, na resolução ou no FPS escolhidos pelo professor.
- Mudanças na interface do aluno ou do professor além dos logs (nenhum aviso novo na tela).

### Allowed Paths

- `apps/backend/internal/webrtc/**`
- `apps/backend/internal/signaling/**`
- `apps/backend/internal/ops/service.go`, `apps/backend/internal/ops/*_test.go`
- `apps/backend/cmd/server/main.go` (só a ligação do callback do vigia, como o `SetOnTrackReady`) e
  `apps/backend/cmd/server/*_test.go`
- `apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`, `apps/desktop/src/renderer/hooks/publisherStats.ts`,
  `apps/desktop/src/renderer/hooks/*.test.ts`
- `apps/web/src/hooks/useWebRTCSubscriber.ts`, `apps/web/src/hooks/qualityReport.ts`, `apps/web/src/hooks/*.test.ts`
- `apps/web/src/ops/RoomView.tsx`, `apps/web/src/ops/ops.test.tsx`
- `apps/web/e2e/**`
- `packages/types/src/index.ts`
- `spec-kit/specs/059-estabilidade-da-transmissao/**`, `spec-kit/specs/001-screen-share-core/contracts/signaling.md`,
  `spec-kit/specs/058-painel-de-diagnostico/contracts/ops-api.md`, `spec-kit/docs/adrs/0015-*.md`
- `docs/requirements/functionals/RF005-*.md`, `docs/requirements/functionals/RF025-*.md`,
  `docs/requirements/non-functionals/RNF009-*.md`
- Versão: `package.json`, `package-lock.json`, `apps/*/package.json`, `packages/*/package.json` (só via
  `npm run bump`)

### Prohibited Paths

- `apps/desktop/src/main/**`
- `apps/desktop/src/renderer/hooks/useScreenCapture.ts` e `apps/desktop/src/renderer/pages/**`
- `apps/web/src/pages/**`, `apps/web/src/components/**`
- `apps/backend/internal/auth/**`, `apps/backend/internal/room/**`, `apps/backend/internal/ops/{handler,credentials,setup_token}.go`
- `apps/backend/go.sum`; `apps/backend/go.mod`, exceto a promoção de `github.com/pion/logging` v0.2.4 de indireta
  para direta (T5901), na mesma versão
- `.github/**`

### Dependencies

- `github.com/pion/webrtc/v3` v3.3.0, `github.com/pion/interceptor` v0.1.29, `github.com/pion/rtp`,
  `github.com/pion/rtcp`, `github.com/pion/logging` v0.2.4 (de indireta para direta), todas já no `go.mod`.
- ADR 0014 (aprovada). ADR 0015 só como proposta.

### Non-Goals

- Garantir 1080p60 para todos os alunos num Wi-Fi saturado: quem não cabe desce de camada.
- Controle manual de camada pelo aluno ou pelo professor.
- Gravação, TURN ou operação fora da LAN.

## 11. Constitution Check

- [x] Princípio I: spec aprovada antes do código.
- [x] Princípio II: `quality-report` e `publisher-renegotiate` autorizados no servidor (§6).
- [x] Princípio III: uma upstream, encaminhamento sem reencode (ADR 0014).
- [x] Princípio IV: metas medidas no loadtest, nas amostras e na aula real (§7).
- [x] Princípio V: contratos atualizados na T5900, antes do código.
- [x] Princípio VI: Scope Lock e paths por tarefa.
- [x] Princípio VII: abstrações com consumidor real (`layer.go`, `layerpolicy.go`, `keyframe.go`, `pionlog.go`).
- [x] Princípio VIII: converge em T5905 (PR 1) e T5912 (PR 2).

## 12. Decision Log

- Pacer `NoOp` no GCC: o encaminhamento já é tempo real, e o pacer com balde furado acrescentaria fila e latência por
  aluno. O GCC fica só como estimador.
- API separada para os assinantes: o interceptor `cc` não entra na PC do publisher, cujo BWE é do navegador.
- Entrada em `h`: corta o pico de 1080p a cada entrada e sobe em 5 a 10 s se houver folga.
- A ordem das `sendEncodings` vai da menor para a maior (`q`, `h`, `f`), como o Chrome espera para o simulcast.
