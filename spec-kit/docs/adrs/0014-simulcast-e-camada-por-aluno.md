# ADR 0014 — Simulcast do professor e camada de vídeo por aluno na SFU

Status: APROVADA
Data: 2026-12-11
Feature impactada: `059-estabilidade-da-transmissao` (nova); complementa a regra de arquitetura WebRTC (`AGENTS.md` §2) e
o Princípio III da constitution, sem substituí-los.

## Contexto

Duas aulas reais na 2.3.4, em 04/12/2026 (até 12 alunos) e 10/12/2026 (até 16 alunos), foram dadas com o professor em
tela cheia a 60 FPS e o notebook só no Wi-Fi, que é a única rede disponível nas salas. Os logs do app
(`mlab-backend.log`, `mlab-main.log`) e um `webrtc-internals` de um aluno mostram:

- o vídeo do professor chegou à SFU em todas as publicações das aulas (6 de 6 com `Kind=video, video/VP8`);
- em 10/12, para no máximo 16 alunos simultâneos, houve 247 entradas de aluno, 235 quedas de WebSocket e 297
  `disconnected`/87 `failed` de ICE nos assinantes, espalhados por todos os minutos da aula, com picos de 15 a 21 por
  minuto;
- no aluno do dump, o vídeo chegou em 1920×1080, mas foi exibido a 11–15 FPS, com 37 congelamentos (43 s parado), 776
  quadros descartados, 3,7% de perda, 11 PLIs e decodificação VP8 em software (`libvpx`,
  `powerEfficientDecoder=false`).

Como é hoje:

- o desktop publica **uma** codificação de vídeo, 1080p60 a 6 Mbps, com piso travado em 4,5 Mbps
  (`x-google-min-bitrate` em `enforceHighBitrateSDP`, `apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`);
- a SFU (`apps/backend/internal/webrtc/room.go`) cria uma única `TrackLocalStaticRTP` de vídeo por sala e escreve nela
  todos os pacotes do professor, e todos os alunos recebem a mesma track;
- o backend roda no notebook do professor (ADR 0002, ADR 0005). O controle de banda do encoder só vê o enlace
  professor→SFU, que é local e não tem limite, então **nunca reduz a taxa**. Com 16 alunos, o notebook precisa enviar
  cerca de 16 × 6 Mbps ≈ 100 Mbps pelo Wi-Fi;
- um aluno com rede ou máquina fraca não tem para onde descer: ou recebe 1080p60, ou congela. Os keyframes pedidos por
  ele (PLI, entradas e reconexões) saem em 1080p para todos os alunos.

## Problema

Como manter 1080p no FPS escolhido para quem consegue recebê-lo e, ao mesmo tempo, impedir que alunos com rede ou
máquina fraca congelem e saturem o Wi-Fi da sala, sem transcodificar no servidor e sem abandonar a SFU com uma
upstream?

## Opções consideradas

### Opção A — Manter uma codificação e só reduzir a taxa quando a rede saturar

O encoder do professor passa a reagir à pior rede entre os alunos, por exemplo pelo REMB mínimo repassado ao
publisher. É simples, mas **todos** perdem qualidade por causa do pior aluno. Isso é uma regressão de qualidade para
quem tem boa rede, o que o responsável rejeitou.

### Opção B — Simulcast: o professor publica 3 camadas e a SFU escolhe uma por aluno

O professor envia a mesma tela em três codificações independentes, como RIDs `f`/`h`/`q` (1080p, 720p e 360p). A SFU
continua recebendo uma única upstream (uma PeerConnection e uma track com 3 streams RTP) e, para cada aluno, encaminha
os pacotes de uma camada, escolhida pela banda, perda e capacidade de decodificação dele. Ela troca de camada só em
keyframe e reescreve SSRC, número de sequência e timestamp. Não há decodificação nem reencode no servidor.

### Opção C — Transcodificar na SFU por aluno

Contraria a regra de arquitetura (`AGENTS.md` §2: "O servidor não deve decodificar e reencodar a tela por aluno") e é
inviável na CPU do notebook do professor.

### Opção D — SVC (camadas temporais/espaciais num único stream, VP9/AV1)

Daria o mesmo resultado com um único stream, mas exige VP9/AV1 SVC no Electron e no navegador de todos os alunos, um
parser de SVC na SFU e encoders mais pesados na CPU do professor. Fica para o futuro.

## Decisão

Opção B, simulcast com camada por aluno:

1. **Publicação.** O app do professor publica o vídeo com `sendEncodings` de 3 camadas: `f` = resolução de captura
   (até 1920×1080) no FPS escolhido (60 ou 30) e com a mesma taxa máxima de hoje (6 ou 4 Mbps); `h` ≈ 1280×720 no FPS
   escolhido; `q` ≈ 640×360 a até 30 FPS. Os valores exatos de taxa e FPS de `h` e `q` são fixados no `clarify.md` da
   059. O áudio não muda. Se o navegador do professor não aceitar simulcast, ele publica uma camada só, como hoje.
2. **Sem regressão no topo.** A camada `f` mantém resolução, FPS e taxa máxima atuais. Um aluno com rede e máquina
   boas recebe o mesmo que hoje. O piso `x-google-min-bitrate` deixa de existir com simulcast, porque o limite passa a
   ser por camada (`encodings[].maxBitrate`).
3. **Encaminhamento.** A SFU guarda as 3 streams do professor e cria, para cada aluno, uma track local que recebe os
   pacotes de uma camada, reescrevendo SSRC, sequência e timestamp para o aluno ver uma track contínua. A troca de
   camada só ocorre no keyframe da camada de destino, e o PLI vai só para ela. O SDP do aluno não muda: ele continua
   recebendo uma track de vídeo e uma de áudio.
4. **Escolha da camada no servidor**, por aluno, a partir de:
   - banda estimada pela SFU (GCC do `pion/interceptor`, já dependência, com TWCC já negociado);
   - perda e RTT dos Receiver Reports (já coletados para o painel, 058);
   - um relatório periódico do próprio aluno (`quality-report`: FPS decodificado, quadros descartados, congelamentos),
     para detectar máquina fraca, como no dump.

   Os limiares de descida e subida são fixados no `clarify.md` da 059. O aluno entra em `h` e sobe para `f` quando
   houver folga, o que reduz o pico de entrada.
5. **Arquitetura preservada.** Continua uma upstream do professor para a SFU, com encaminhamento sem decodificar
   (Princípio III). O custo extra é de **CPU de codificação no notebook do professor**, que agora codifica 3 camadas.
   Gate obrigatório: a camada `f` mantém ≥ 58 FPS a 60 FPS sem `qualityLimitationReason=cpu`. Se não mantiver no
   hardware de referência, a 059 cai para 2 camadas (`f` + `q`), conforme o clarify.
6. **Codec.** Esta ADR não muda o codec padrão (VP8). A troca para H.264, que tem decodificação por hardware mais comum
   nos alunos, é decidida em ADR própria (0015), depois de benchmark. O encaminhador já detecta keyframe de VP8 e de
   H.264.

## Consequências

### Positivas

- Alunos com rede ou máquina fraca descem para 720p ou 360p em vez de congelar, e os bons continuam em 1080p no FPS
  escolhido.
- Menos tráfego no Wi-Fi da sala: cada aluno limitado passa a consumir uma fração da camada `f`.
- Keyframes pedidos por um aluno fraco saem só na camada dele, sem rajada de 1080p para todos.
- O painel (058) passa a mostrar a camada de cada aluno.

### Negativas

- Mais CPU de codificação no notebook do professor, mitigada pelo gate do item 5.
- O encaminhador da SFU ganha estado por aluno (camada, reescrita de seq/timestamp, estimador de banda), e a escolha
  de camada precisa de testes próprios.
- Um contrato novo de sinalização (`quality-report`) e a oferta do professor com `a=simulcast`/`a=rid`.
- O loadtest e o e2e precisam publicar simulcast.

## Impacto em specs/contracts/tasks

- Nova feature `spec-kit/specs/059-estabilidade-da-transmissao/` (spec, clarify, plan com Scope Lock, checklists,
  tasks, analyze, converge).
- `spec-kit/specs/001-screen-share-core/contracts/signaling.md`: oferta do professor com simulcast; eventos
  `quality-report` (aluno→servidor) e `publisher-renegotiate` (servidor→professor, da mesma feature).
- `spec-kit/specs/058-painel-de-diagnostico/contracts/ops-api.md`: campo `layer` nas métricas por aluno.
- `docs/requirements/**`: espelho dos RF/RNF novos.
- `AGENTS.md` §9: incluir esta ADR na lista de ADRs aprovadas, depois da aprovação.
- Versão: MINOR (`docs/versionamento.md` §2): capacidade nova e adições compatíveis em contrato.

## Aprovação humana

- Responsável: MateusARJ
- Data: 2026-12-11
