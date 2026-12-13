# Converge: Estabilidade da transmissão em sala — Blocos A (PR 1) e B (PR 2)

Feature: `059-estabilidade-da-transmissao`
Mode: READ-ONLY sobre o código (só este arquivo e o `tasks.md` são escritos)
Data: 2026-12-11
Commits avaliados: `9617be5` (ADR 0014) a `bdd8ebf` (T5904), na branch `feat/estabilidade-transmissao`
Status: OPEN

## Entradas

- `spec.md` (RF-5901 a RF-5915), `clarify.md` (C-5901 a C-5911), `plan.md`, `tasks.md`, `contracts/signaling-media.md`
- Escopo deste converge: **Bloco A** (T5900 a T5905). O Bloco B (simulcast, T5906 a T5912) e a T5913 seguem
  pendentes, no PR 2.
- Ambiente das medições: Windows 11, 4 CPUs lógicas, 11,7 GB de RAM; Go 1.26.11 (toolchain do cache de módulos,
  `GOTOOLCHAIN=local`, sem cgo, por isso sem `-race` local; o CI do PR roda `go test -race` em `signaling` e
  `cmd/server`); Node 26.15.0 (`NODE_OPTIONS=--no-experimental-webstorage`, #188).
- Suítes na branch, depois da T5904:
  - backend: `go vet ./...` limpo; `go test -count=1 ./...` verde em todos os pacotes;
  - desktop: 39 arquivos e 432 testes verdes, `tsc --noEmit` limpo;
  - web: 7 arquivos e 110 testes verdes, `tsc --noEmit` limpo; `packages/types` com lint verde;
  - e2e do aluno (`npx playwright test --retries=0`), 15 testes com o A22 novo: **10 rodadas seguidas, 150 de 150**,
    sem falha (critério da #187). Na `main`, antes, eram 2 rodadas com falha em 6 (A3, A10, A15).
  - loadtest da SFU (`go test -tags loadtest`, 40 assinantes), comparado com a `main` (`93044f0`) **na mesma máquina**,
    em rodadas alternadas:

| Perfil | Rodadas | FPS médio recebido | Perda pós-NACK máx | p95 encaminhamento (mediana) | CPU (mediana) |
|---|---|---|---|---|---|
| 60 FPS / 6 Mbps — `main` | 6 | 59,8–60,0 | 0% | 15,9 ms (7,9–37,0) | 1,47 núcleo |
| 60 FPS / 6 Mbps — branch | 6 | 59,6–60,0 | 0,15% (1 rodada) | 12,6 ms (7,9–408,7) | 1,56 núcleo |
| 30 FPS / 4 Mbps — `main` | 11 | 30,0 | 0% | 17,7 ms (14,2–19,0) | 1,26 núcleo |
| 30 FPS / 4 Mbps — branch | 11 | 30,0 | 0% | 18,5 ms (13,1–22,4) | 1,23 núcleo |

  Os valores altos da branch a 60 FPS (408,7 e 103,9 ms) saíram nas duas primeiras rodadas, logo depois de a máquina
  ficar sem memória durante a instalação do Chromium do Playwright, e não se repetiram nas 4 seguintes (7,9 a 12,9 ms).
  O perfil de CPU da branch (`-cpuprofile`, 30 FPS) mostra o tempo no envio UDP e no SRTP do Pion, o mesmo caminho da
  `main`. O laço do `OnTrack` (com o filtro de payload type) tem custo próprio zero, e o logger do Pion não aparece.

## 1. Requisitos atendidos

| Requisito | Evidência |
|---|---|
| RF-5901 | `webrtc/pionlog.go`, `sfu.go`; `pionlog_test.go` (escopos, deduplicação de 10 s, uma linha, sem SDP) |
| RF-5902 | `room.go` (`OnICEConnectionStateChange`/`OnConnectionStateChange` do publisher) |
| RF-5903 | `desktop/.../publisherStats.ts`, `useWebRTCPublisher.ts`; `publisherStats.test.ts` |
| RF-5904 | `webrtc/codec.go`, `room.go` (`OnTrack`); `codec_test.go` (vídeo com `audio/PCMU` vira VP8; filtro de PT) |
| RF-5905, RN-5902 | `room.go` (`armVideoWatch`), `signaling/hub.go` (`onVideoMissing`), `cmd/server/main.go`; `codec_test.go` (vigia), `hub_renegotiate_test.go`, `useWebRTCPublisher.test.ts` |
| RF-5906 | `web/.../useWebRTCSubscriber.ts` (`ws.onopen`, `sendSignal`); `useWebRTCSubscriber.test.ts`; e2e A22 |
| RF-5907 | `useWebRTCSubscriber.ts` (`requestIceRestart`), `hub.go` (`ice_restart`), `room.go` (`restartSubscriberICE`); `subscriber_media_test.go`, `hub_media_test.go`, testes do hook |
| RF-5908 | `room.go` (sem ticker; `connectedOnce`; `keyFrameCooldown` = 1 s), `hub.go` (sem PLI no registro e na assinatura), `useWebRTCSubscriber.ts`; `keyframe_control_test.go`, `hub_keyframe_test.go`, teste do hook; e2e A3/A10/A15 nas 10 rodadas |
| RF-5909 | `room.go` (`sendPLILocked` só com PLI) |
| C-5911 | `room.go` (`armMediaDown`, `subscriberLeft`/`subscriberReturned`); `subscriber_media_test.go`, `hub_media_test.go` |
| RNF-5904 | `pionlog.go` (300 caracteres, uma linha, deduplicação), `publisherStats.ts` (sem token nem SDP) |
| RNF-5905 | `go.mod`: só `pion/logging` v0.2.4 passou de indireta a direta; `go.sum` intacto; nada novo no npm |
| RNF-5906 | temporizadores e estado no `Room`, parados em `close()` |
| RNF-5907 (bloco A) | `publisher-renegotiate` vindo de cliente é ignorado (`hub_renegotiate_test.go`); `ice_restart` só refaz a conexão do próprio aluno |

## 2. Requisitos parcialmente atendidos

| Requisito | O que falta | Evidência |
|---|---|---|
| RNF-5901 | A meta compara com os números absolutos da 058 (60 FPS: 7,58 ms; 30 FPS: 17,35 ms), que nem a `main` repete nesta máquina (60 FPS: 7,9 a 37,0 ms). A comparação feita foi lado a lado com a `main`, na mesma máquina, e ficou empatada (tabela acima). A camada `f` do simulcast entra no PR 2 | loadtest acima |
| RF-5910 a RF-5915, RNF-5902, RNF-5903, RN-5901, RN-5903 | Bloco B (simulcast, camada por aluno, `quality-report`, painel) e T5913 (codec) | PR 2 |
| spec §11 (aula real) | validação em aula no cenário de C-5908, com os logs novos | depende do responsável |

## 3. Divergências (código ≠ spec/plan/contrato)

Nenhuma.

## 4. Código sem requisito (implementado fora de spec/task)

| Comportamento | Onde | Encaminhamento |
|---|---|---|
| `pliWriter` (substitui o envio do PLI só nos testes do limitador) | `room.go` | apoio de teste da T5903; sem efeito em produção |

## 5. Testes faltantes

- Nenhum automatizado para o bloco A. O efeito real na sala (quedas e congelamentos) só se mede na aula (spec §11).

## 6. Novas tasks necessárias

- Nenhuma no bloco A. O bloco B segue em T5906 a T5913.

## 7. Desvios registrados

| Issue | Labels | Bloqueante? | Situação |
|---|---|---|---|
| #187 | bug, desvio, area:backend, area:web | não | corrigida neste PR (formas 2 e 3: vigia e codec; forma 1: reinício de ICE e fim das rajadas de keyframe); e2e com 10 rodadas limpas |
| #188 | bug, desvio, area:web | não | aberta: testes do web com Node 26 pedem `--no-experimental-webstorage` |
| #193 | bug, desvio, area:backend | não | corrigida na T5905a: limpeza da mídia que podia fechar a conexão nova, temporizadores órfãos depois da remoção pelo painel (058) e aviso de vídeo ausente perdido na pausa |

## 8. Impacto de versão

| Nível | Versão resultante | Justificativa |
|---|---|---|
| PATCH | 2.5.1 | T5905a: correção de defeitos do bloco A (#193), sem mudança de capacidade nem de contrato |
| MINOR | 2.5.0 | capacidade nova (republicação automática, mídia do aluno mantida, reinício de ICE pelo servidor) e adições compatíveis em contrato (`publisher-renegotiate`, `subscribe-request.ice_restart`), sem remover campo, rota ou evento (`docs/versionamento.md` §2; C-5909) |

## 8a. Correções da revisão do bloco A (T5905a, #193)

Depois do merge do #191, a revisão automática do PR apontou dois defeitos, e a análise da convivência com o painel
(058) achou um terceiro:

| Defeito | Correção | Evidência |
|---|---|---|
| A limpeza de 30 s conferia a conexão, soltava o lock e fechava pelo ID: podia fechar a conexão nova do aluno | conferência e remoção sob o mesmo `r.mu` (`closeSubscriberPC`, `removeSubscriberLocked`); cada temporizador guarda a conexão que capturou (`pcTimer`) | `TestRoom_TemporizadorAntigoNaoFechaConexaoNova` |
| Remover pelo painel (`CloseSubscriber`) não desarmava os temporizadores da 059; com o aluno de volta, a limpeza não armava | `closeSubscriber` desarma `mediaDown`/`signalingGone`; `armMediaDown` substitui a sobra de conexão antiga | `TestRoom_RemocaoPeloPainelDesarmaTemporizadores`, `TestRoom_SobraDeTemporizadorAntigoNaoBloqueiaONovo` |
| O aviso de vídeo ausente com a transmissão pausada era descartado e nunca voltava | o hub guarda o aviso (`videoMissingPending`) e o trata na retomada, salvo `stream-started` | `TestRenegociacao_AvisoDuranteAPausaETratadoNaRetomada` (falha na `main` @ `1044114`, passa com a correção), `TestRenegociacao_VideoQueChegaDuranteAPausaCancelaOAviso` |

O terceiro apontamento da revisão (ICE `failed` com o WebSocket caído vira conexão nova) segue o RF-5906 e não muda.
Checks: `go vet ./...` e `go test ./...` verdes; e2e do aluno `--retries=0` em 2 rodadas, 30 de 30.

## 9. Resultado

- [x] OPEN — o bloco A convergiu; seguem pendentes o bloco B (PR 2), a T5913 e a validação em aula.
- [ ] CONVERGED

---

# Bloco B (PR 2) — simulcast e camada por aluno

Data: 2026-12-12
Commits avaliados: `a17c4b0` (revisão de C-5903) a `6330502` (loadtest), na branch `feat/simulcast-camada-por-aluno`,
a partir da `main` `c851914`
Status: OPEN

## B. Entradas

- `spec.md` (RF-5910 a RF-5914, RNF-5901 a RNF-5907, RN-5901, RN-5903), `clarify.md` (C-5901 a C-5903 com as revisões
  de 2026-12-11 e o ajuste de 2026-12-12, C-5910), `plan.md` §3.5 a §3.9, `tasks.md` (T5906 a T5912), ADR 0014,
  `contracts/signaling-media.md` e `contracts/ops-api.md` (058).
- Mesmo ambiente do bloco A (Windows 11, 4 CPUs lógicas, Go 1.26.11 sem `-race` local, Node 26.15.0 com
  `--no-experimental-webstorage`).
- Suítes na branch, depois do último commit:
  - backend: `go vet ./...` e `go vet -tags loadtest ./internal/webrtc/` limpos; `go test -count=1 ./...` verde em
    todos os pacotes;
  - desktop: 41 arquivos e 445 testes verdes; web: 8 arquivos e 116 testes verdes; `npm run lint` com 5 de 5 tarefas;
  - `npm run spec:check` PASS;
  - e2e do aluno (`npx playwright test --retries=0`), 16 testes com o A23 novo (entra em 640 px e sobe para 960 px
    com o publisher em 3 camadas): **10 rodadas seguidas, 160 de 160**.

### Loadtest (40 alunos, mesma máquina, rodadas alternadas com a `main` `c851914`)

O publisher sintético da branch envia as 3 camadas e responde ao PLI de cada uma com keyframe. Na cópia da `main`, só
para esta comparação (sem commit), o publisher também passou a responder ao PLI com keyframe, para medir o mesmo
"tempo até o 1º keyframe". Números da branch depois do ajuste de C-5903 de 2026-12-12.

| Perfil | Rodadas | FPS mín. (bons, `f`) | Perda pós-NACK máx. | p95 encaminhamento, mediana (faixa) | CPU, mediana | 1º keyframe, p50 | Descidas falsas |
|---|---|---|---|---|---|---|---|
| 30 FPS — `main` | 6 | 30,0 | 0% | 22,5 ms (22,4–22,7) | 1,75 núcleo | 2.393 ms (2 rodadas) | — |
| 30 FPS — branch | 12 | 30,0 | 0% | 23,4 ms (23,1–23,7) | 1,85 núcleo | 1.894 ms | 0 |
| 60 FPS — `main` | 6 | 59,8 | 0% | 11,7 ms (11,3–32,7) | 1,84 núcleo | 2.378 ms (2 rodadas) | — |
| 60 FPS — branch | 7 | 60,0 | 0% | 11,6 ms (11,4–11,6) | 1,91 núcleo | 1.912 ms | 0 |
| 30 FPS — branch, 25% com 10% de perda | 2 | 30,0 | 0% | 21,2 ms | 1,78 núcleo | — | 0 (10/10 limitados desceram) |
| 60 FPS — branch, 25% com 10% de perda | 2 | 60,0 | 0% | 11,2 ms | 1,87 núcleo | — | 0 (10/10 limitados desceram) |
| 30 FPS — branch, sem simulcast | 1 | 30,0 | 0% | 23,7 ms | 1,86 núcleo | 1.929 ms | — |
| 60 FPS — branch, sem simulcast | 1 | 60,0 | 0% | 11,1 ms | 1,79 núcleo | 1.899 ms | — |

- **Tempo de entrada.** O "1º pacote" da branch (p50 ~1,9 s) é ~0,6 s maior que o da `main` (~1,3 s), porque a SFU
  só entrega a partir de um keyframe. Na `main`, os primeiros pacotes não decodificam; o primeiro quadro visível
  depende do keyframe, que chegava em ~2,4 s. Até o primeiro quadro decodificável, a branch é ~0,5 s mais rápida.
- **Troca de camada:** da decisão à camada nova, máximo de 56 ms em todas as rodadas (RNF-5903: até 2 s; a
  resolução da medição é de 20 ms).
- **Upload do professor:** 6,07 Mbps (30 FPS) e 9,21 Mbps (60 FPS) com as 3 camadas, contra 4,05 e 6,07 Mbps numa
  camada. Esse trecho vai do app ao backend embarcado na mesma máquina (localhost), sem passar pelo Wi-Fi.
- **Descidas falsas antes do ajuste.** Com a regra de C-5903 de 2026-12-11, 3 de 18 rodadas tiveram um aluno de rede
  boa que desceu de camada. Com o log da SFU ligado, o traço mostrou um só evento de sobrecarga do GCC na rajada de
  keyframes da subida dos outros alunos. O ajuste de 2026-12-12 (banda baixa só conta com a estimativa sem subir, e
  a descida por banda exige 3 avaliações) zerou as descidas falsas nas 22 rodadas seguintes. Os alunos com perda
  continuam descendo pela regra de perda, em 2 avaliações.

## B1. Requisitos atendidos

| Requisito | Evidência |
|---|---|
| RF-5910 | `desktop/.../useWebRTCPublisher.ts` (`simulcastLayers`, `buildVideoSenderParameters`, `addPublisherVideo`, `enforceHighBitrateSDP(simulcast)`), `publisherStats.ts` (fallback de CPU de C-5902); `publisherSimulcast.test.ts`; e2e A23 |
| RF-5911 | `webrtc/layer.go` (`subscriberVideo`: reescrita de SSRC, sequência e timestamp; troca só no keyframe), `keyframe.go`, `room.go` (PLI por camada); `layer_test.go`, `keyframe_test.go`, `simulcast_test.go` (`AlunoRecebeUmaCamadaETrocaSemSalto`) |
| RF-5912 | `webrtc/layerpolicy.go` (`decide`, `measureLayers`), `room.go` (`evaluateLayers`), `sfu.go` (GCC por conexão); `layerpolicy_test.go`; loadtest |
| RF-5913 | `web/src/hooks/qualityReport.ts`, `useWebRTCSubscriber.ts`; `signaling/message.go` (`parseQualityReport`), `hub.go` (`onQualityReport`); `qualityReport.test.ts`, `useWebRTCSubscriber.test.ts`, `hub_quality_test.go` |
| RF-5914 | `webrtc/stats.go` (`layer`, `layer_reason`), `web/src/ops/RoomView.tsx`; `stats_test.go`, `ops/service_test.go`, `ops.test.tsx` |
| RNF-5903 | troca só no keyframe da camada de destino (`layer_test.go`); loadtest: máximo de 56 ms da decisão à camada nova |
| RNF-5905 | `go.mod`, `go.sum` e `package-lock.json` sem mudança; o GCC vem do `pion/interceptor` v0.1.29 já presente |
| RNF-5906 | camadas, estimadores, relatórios e motivos no `Room`, apagados na saída do aluno e no `close()` |
| RNF-5907 | `quality-report` só de `aluno`, sobre si mesmo, 1/s, faixas de C-5910, inválido descartado (`hub_quality_test.go`) |
| RN-5901 | `TestEvaluateLayers_UmAlunoRuimNaoMudaOsOutros`; loadtest com 25% limitados: os outros 30 ficam em `f` |
| RN-5903 | `TestSimulcast_SemSimulcastViraCamadaUnica`, `TestSFU_SemSimulcastAlunoRecebeACamadaUnica`; loadtest sem simulcast |

## B2. Requisitos parcialmente atendidos

| Requisito | O que falta | Evidência |
|---|---|---|
| RNF-5901 | A camada `f` mantém 1080p, o FPS e a taxa máxima de hoje (6 ou 4 Mbps), e no loadtest os alunos bons recebem 30,0 e 60,0 FPS. O p95 ficou a +4% (30 FPS) e −1% (60 FPS) da `main` na mesma máquina; como no bloco A, os números absolutos da 058 não se repetem nesta máquina nem na `main`. Falta a confirmação em aula | loadtest acima |
| RNF-5902 | CPU do professor com 3 camadas a 60 FPS no hardware de referência (C-5908); o fallback de C-5902 está implementado e testado | validação em aula |
| RF-5915 | T5913 (VP8 × H.264, ADR 0015 proposta), depois da validação em aula | — |
| spec §11 (aula real) | roteiro de validação no cenário de C-5908 (Wi-Fi, tela cheia, 60 FPS, 15+ alunos), com o painel mostrando a camada e o motivo de cada aluno | depende do responsável |

## B3. Divergências (código ≠ spec/plan/contrato)

Nenhuma. As regras de camada seguem C-5903 com as revisões aprovadas de 2026-12-11 e 2026-12-12.

## B4. Código sem requisito

| Comportamento | Onde | Encaminhamento |
|---|---|---|
| `rtpWriter` (interface da track do aluno, para os testes do encaminhador) | `layer.go` | apoio de teste da T5907; sem efeito em produção |

## B5. Testes faltantes

- O efeito real na sala (FPS exibido, congelamentos, camadas por aluno no Wi-Fi) só se mede na aula (spec §11).

## B6. Novas tasks necessárias

- Nenhuma. Seguem a T5913 e a validação em aula.

## B7. Desvios registrados

| Issue | Labels | Bloqueante? | Situação |
|---|---|---|---|
| #188 | bug, desvio, area:web | não | segue aberta: testes do web com Node 26 pedem `--no-experimental-webstorage` |

Nenhum desvio novo no bloco B.

## B8. Impacto de versão

| Nível | Versão resultante | Justificativa |
|---|---|---|
| MINOR | 2.6.0 | capacidade nova (simulcast, camada por aluno, `quality-report`, camada no painel) e adições compatíveis em contrato (`quality-report`, `layer` e `layer_reason` nas métricas do painel), sem remover campo, rota ou evento; sem simulcast, o vídeo segue como antes (RN-5903) (`docs/versionamento.md` §2) |

## B8a. Correções da revisão do PR 2

| Apontamento | Correção | Evidência |
|---|---|---|
| Codex: o `request-keyframe` do aluno (vídeo congelado) pedia keyframe às 3 camadas | o pedido do aluno vai só para a camada que ele recebe (`RequestSubscriberKeyFrame`), com o mesmo limite; o do professor continua valendo para todas (RF-5911) | `TestHub_RequestKeyFrame_AlunoPedeSoASuaCamada`, `TestKeyframes_PLISoNaCamadaDoAluno` |
| Codex: banda baixa e perda na mesma avaliação contavam como banda (3 avaliações) | a banda passa a ser a última causa; a outra causa desce em 2 avaliações (clarify C-5903) | `TestDecide_BandaEPerdaJuntasDescemPelaPerda` |
| CodeQL: conversão de `int64` para `int` no `quality-report` | os campos ficam em `int64` do parse até a escolha de camada, sem conversão; as faixas de C-5910 não mudam | `hub_quality_test.go` |

Checks: `go vet ./...` e `go test ./...` verdes.

## B9. Resultado

- [x] OPEN — o bloco B convergiu no código e nas medições locais; seguem pendentes a validação em aula (RNF-5901 em
  sala, RNF-5902 e spec §11) e a T5913.
- [ ] CONVERGED
