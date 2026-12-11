# Converge: Estabilidade da transmissão em sala — Bloco A (PR 1)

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
