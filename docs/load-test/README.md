# Teste de carga do SFU

O teste de carga real fica em `apps/backend/internal/webrtc/loadtest_test.go` (001/T034, C-07; critérios da 059).
Ele não está nesta pasta porque precisa importar o pacote `internal/webrtc`, que o Go só permite importar de dentro
de `apps/backend`.

> O antigo `docs/load-test/load_test.go` (T020) foi apagado em 2026-11-01. Ele comparava números fixos escritos no
> próprio arquivo com as metas, sem subir o SFU, e por isso sempre passava (ver
> `spec-kit/specs/001-screen-share-core/converge.md`).

## Como rodar

```bash
npm run test:load -w @mlab/backend
# ou, dentro de apps/backend:
go test -tags loadtest -run TestLoad_SFUFanout -v -count=1 -timeout 10m ./internal/webrtc/
```

O teste usa a build tag `loadtest` e não roda no `go test ./...` comum.

**Não rode junto com `go test ./...`.** A SFU usa a faixa UDP 50000–50100 (101 portas), a mesma dos outros testes do
backend; rodar os dois ao mesmo tempo contaminou uma rodada em 2026-11-01. A faixa também limita o teste a 100
assinantes: acima disso alguns ficam sem porta, não conectam e o teste reprova.

| ENV | Padrão | Uso |
|---|---|---|
| `MLAB_LOADTEST_SUBSCRIBERS` | 40 | número de assinantes |
| `MLAB_LOADTEST_SECONDS` | 20 | duração da janela de medição |
| `MLAB_LOADTEST_FPS` | 30 | quadros por segundo enviados (a camada `f`) |
| `MLAB_LOADTEST_MBPS` | 4 | bitrate do publisher; só inteiro |
| `MLAB_LOADTEST_OUT` | — | caminho para gravar o resultado em JSON |
| `MLAB_LOADTEST_SFU_LOGS` | — | `1` mantém os logs do SFU |
| `MLAB_LOADTEST_SIMULCAST` | 1 | `0` publica numa camada só, como antes da 059 |
| `MLAB_LOADTEST_LIMITED_PCT` | 0 | % de assinantes com perda simulada |
| `MLAB_LOADTEST_LOSS_PCT` | 10 | % de perda dos assinantes limitados |

O resultado depende de a máquina estar ociosa: em 2026-12-16, num i3 de 2 núcleos físicos com muitas sessões abertas,
os perfis reprovaram de forma intermitente (perda de 5% a 100%, CPU do processo acima de 2 núcleos); com a máquina
ociosa os 3 perfis passaram 6 de 6 (issue #207). Para comparar, use o runner do CI e feche os outros programas antes de
rodar localmente. A entrada p95 local (4,9 a 6,4 s) é maior que a do runner (~1 s) por causa do A-1 (issue #204).

Perfis usados no CI: 30 FPS/4 Mbps; 60 FPS/6 Mbps (`FPS=60 MBPS=6`); 30 FPS com 25% de limitados (`LIMITED_PCT=25`).

## O que é medido

O teste sobe o `SFUService` real com a configuração de produção (faixa UDP 50000–50100, IP físico detectado),
conecta um publisher Pion que envia RTP VP8 sintético e N assinantes Pion. Tudo roda no mesmo processo, mas o
tráfego passa pela pilha UDP do sistema operacional.

Por padrão o publisher envia as três camadas de simulcast (`q`, `h`, `f`, com a `f` no FPS e na taxa pedidos) e
responde ao PLI de cada camada com um keyframe dela. Os assinantes entram em `h` e a SFU os leva a `f`; a janela de
medição só começa quando todos os assinantes bons estão em `f`. Os assinantes limitados recebem com perda simulada
(sem NACK) e devem descer de camada sem afetar os outros (RN-5901).

- FPS e bitrate recebidos por assinante bom (camada `f`);
- perda de pacotes depois das retransmissões (NACK);
- tempo de entrada: do pedido de oferta ao SFU até o primeiro pacote, com todos entrando ao mesmo tempo, e até o
  primeiro keyframe;
- latência de encaminhamento publisher → SFU → assinante;
- trocas de camada (da decisão da SFU até o keyframe da camada nova);
- upload do publisher (uma única upstream);
- CPU e memória do processo de teste.

## Critérios de reprovação

O teste reprova (RNF-5901, RNF-5903, RN-5901 da 059) se:

1. algum assinante não conectar ou ficar sem mídia;
2. o FPS mínimo dos assinantes bons ficar abaixo de 29 (perfil de 30 FPS) ou de 58 (perfil de 60 FPS);
3. a perda máxima dos assinantes bons chegar a 2%;
4. algum assinante bom não ficar na camada de topo ou descer de camada;
5. algum assinante limitado não descer de camada;
6. uma troca de camada levar mais de 2 s.

Os demais números são registrados, não reprovados. Não há limite para o tempo de entrada.

## No CI

`.github/workflows/loadtest.yml` roda os três perfis, cada um num job isolado (a faixa UDP é compartilhada), com os
mesmos critérios, sem afrouxar no runner (063/C-6301). Dispara por `workflow_dispatch` (assinantes, FPS, simulcast e % de
limitados) e em PR para a `main`. O resultado vai para o resumo do job e para o log em JSON, sem artefato. O job não é
check obrigatório (063/RN-6301).

## O que não é medido

- RTT e latência ponta a ponta em rede real (RNF-08);
- captura, encode e decode do vídeo no app (o payload é sintético);
- CPU isolada do backend (RNF-15): o número do teste inclui o publisher e todos os assinantes, então é um limite
  superior;
- áudio (Opus) e carga de WebSocket/sinalização;
- o hub: o teste chama a SFU direto, então não mede o chat parado durante entradas simultâneas (issue #204).

Esses itens continuam como medição manual com o app e uma rede reais.

## Resultados registrados

- `docs/metrics/loadtest-2026-11-01.md`: primeira rodada do teste real;
- `spec-kit/specs/058-painel-de-diagnostico/converge.md` e `spec-kit/specs/059-estabilidade-da-transmissao/converge.md`:
  rodadas da 058 (60 FPS) e da 059 (simulcast, comparação com a `main`);
- `docs/metrics/loadtest-2026-12.md`: linha de base atual e execuções do CI (063/T6303).
