# Spec: Estabilidade da transmissão em sala

Status: APPROVED
Feature ID: `059-estabilidade-da-transmissao`
ADR: `spec-kit/docs/adrs/0014-simulcast-e-camada-por-aluno.md` (aprovada em 2026-12-11)

## 1. Objetivo

Nas aulas de 04/12/2026 e 10/12/2026 (2.3.4, professor em tela cheia a 60 FPS, notebook só no Wi-Fi, até 16 alunos)
os alunos viram a tela congelar e caíram da transmissão o tempo todo. Em 10/12 foram 247 entradas de aluno para no
máximo 16 conectados, 235 quedas da sinalização e 384 quedas de mídia (`disconnected`/`failed`), espalhadas pela aula
inteira. Um aluno exibia o 1080p a 11–15 FPS, com 37 congelamentos.

O objetivo é que **o aluno com boa rede e boa máquina continue recebendo o mesmo que hoje** (1080p no FPS escolhido
pelo professor), que **o aluno com rede ou máquina fraca receba uma versão mais leve em vez de congelar**, que uma
queda rápida da rede **não derrube o vídeo** de quem já assistia, e que **o vídeo do professor se recupere sozinho** se
não chegar ao servidor.

Evidências: `mlab-backend.log` e `mlab-main.log` das duas aulas e `webrtc_internals_dump.txt` de um aluno, analisados
na ADR 0014 e no §1 do `plan.md`.

## 2. Escopo

### Incluído

- Diagnóstico de mídia no log: avisos internos do WebRTC do servidor, estado da conexão de mídia do professor e
  estatísticas de envio de vídeo do app do professor.
- Correção da track de vídeo do professor criada com codec de áudio e recuperação automática quando o vídeo do
  professor não chega ao servidor (issue #187).
- Manter a mídia do aluno quando só a sinalização cai e fazer o reinício de ICE do aluno funcionar de fato.
- Controle de keyframes: o fim das rajadas de keyframe para todos os alunos.
- Simulcast: o professor publica 3 qualidades, e o servidor entrega a cada aluno a que ele aguenta (ADR 0014).
- Relatório periódico de qualidade enviado pelo aluno ao servidor.
- Camada de cada aluno no painel de diagnóstico (058).
- Medição comparativa VP8 × H.264 e proposta da ADR 0015.

### Não incluído

- Troca do codec padrão, que depende da ADR 0015 aprovada e vira tarefa própria.
- SVC (VP9/AV1), transcodificação no servidor, TURN, mudança de topologia.
- Mudança na captura de tela (`useScreenCapture.ts`), na resolução ou no FPS escolhidos pelo professor.
- Ajustes de rede do roteador ou do Wi-Fi da sala.

## 3. Atores

- **Professor:** transmite a tela pelo app desktop; não precisa fazer nada novo.
- **Aluno:** assiste no navegador; não precisa fazer nada novo.
- **Servidor (SFU):** backend embarcado no app do professor; escolhe a camada de cada aluno.
- **Administrador (058):** vê a camada de cada aluno no painel.

## 4. User Stories

### US-5901 — Aluno com boa rede assiste sem perda

**Como** aluno com rede e máquina boas, **quero** receber a tela em 1080p no FPS escolhido pelo professor, **para**
ver código e texto nítidos e o movimento fluido, como hoje.

**Critérios de aceitação**

- Dado o professor transmitindo a 60 FPS, quando um aluno com rede boa assiste, então ele recebe a camada de topo em
  1080p a ≥ 58 FPS, com a mesma taxa máxima de hoje.
- Dado que outros alunos estão com rede ruim, quando eles descem de camada, então o aluno com rede boa continua na
  camada de topo.

### US-5902 — Aluno com rede ou máquina fraca não congela

**Como** aluno com Wi-Fi ruim ou computador fraco, **quero** receber uma versão mais leve da tela, **para** continuar
acompanhando a aula sem congelar.

**Critérios de aceitação**

- Dado um aluno com perda alta, pouca banda ou FPS decodificado baixo, quando a condição persiste, então o servidor
  passa a enviar a ele uma camada menor, sem tela preta e sem afetar os outros alunos.
- Dado que a rede do aluno melhorou e ficou estável, quando passa o tempo de estabilidade, então ele volta a subir de
  camada.

### US-5903 — Queda rápida da rede não derruba o vídeo

**Como** aluno, **quero** que uma queda rápida da sinalização ou da rede não feche meu vídeo, **para** não ficar com a
tela preta e sem reconectar do zero.

**Critérios de aceitação**

- Dado que o vídeo do aluno está conectado, quando só a sinalização (WebSocket) cai e volta, então o vídeo continua
  sem ser recriado.
- Dado que a mídia do aluno ficou `disconnected` ou `failed`, quando a rede volta, então a mesma conexão é reiniciada
  (ICE restart) antes de ser recriada do zero.

### US-5904 — Vídeo do professor se recupera sozinho

**Como** professor, **quero** que, se meu vídeo não chegar ao servidor ao iniciar a transmissão, o app refaça a
publicação sozinho, **para** não deixar os alunos com tela preta sem eu perceber.

**Critérios de aceitação**

- Dado que a mídia do professor conectou, quando nenhum vídeo chega ao servidor no prazo, então o app refaz a
  publicação automaticamente, até o limite de tentativas.

### US-5905 — Diagnóstico de mídia

**Como** responsável pela instalação, **quero** ver no log e no painel o que aconteceu com a mídia, **para**
entender uma aula ruim sem adivinhar.

**Critérios de aceitação**

- Dado uma aula, quando abro os logs, então vejo o estado da conexão de mídia do professor, os avisos internos do
  WebRTC do servidor e as estatísticas de envio do professor a cada 10 s.
- Dado o painel de diagnóstico, quando abro uma sala, então vejo a camada atual de cada aluno e o motivo da última
  troca.

## 5. Requisitos Funcionais

### Diagnóstico

- RF-5901: o backend grava no log os avisos e erros internos da pilha WebRTC (conexão, ICE, DTLS, SRTP) com o prefixo
  `[Pion]`, sem SDP completo, chaves ou tokens.
- RF-5902: o backend grava no log as mudanças de estado de ICE e de conexão da mídia do professor, como já faz com a
  dos alunos.
- RF-5903: o app do professor grava no `mlab-main.log`, a cada 10 s durante a transmissão, as estatísticas de envio de
  vídeo de cada camada (resolução, FPS enviado, quadros codificados, taxa, motivo de limitação de qualidade e
  implementação do encoder), com o prefixo `[WebRTC Publisher]`.

### Correções do caminho de mídia

- RF-5904: a SFU nunca cria a track de vídeo dos alunos com codec de áudio, nem o contrário. Se o primeiro pacote de
  uma track de vídeo vier com payload type de outro tipo, a SFU descarta esses pacotes, usa o codec negociado do
  mesmo tipo e registra o ocorrido no log.
- RF-5905: se a mídia do professor estiver conectada e nenhum vídeo chegar à SFU no prazo de C-5904, o servidor envia
  `publisher-renegotiate` ao professor, e o app refaz a publicação com a mesma captura, até o limite de C-5904 por
  publicação. Cada tentativa vai para o log. A pausa da transmissão (`stream-pause`) não conta como vídeo ausente.
- RF-5906: quando a sinalização do aluno cai e reconecta, o app do aluno mantém a conexão de mídia se ela estiver
  `connected` ou `completed`, sem pedir nova assinatura nem keyframe; só cria uma nova quando a atual não existe, está
  `failed` ou `closed`, ou quando o servidor anuncia uma transmissão nova (`stream-started`).
- RF-5907: quando a mídia do aluno fica `disconnected` por mais de C-5905 ou vai a `failed`, o aluno pede ao servidor
  um reinício de ICE na mesma conexão (`subscribe-request` com `ice_restart: true`), e o servidor responde com uma
  oferta nova com ICE restart, sem trocar as tracks. Se o reinício falhar no prazo de C-5905, o aluno recria a conexão
  como hoje.
- RF-5908: keyframes só são pedidos ao professor sob demanda: PLI/FIR de um aluno, entrada ou reconexão de um aluno
  (no máximo um por conexão estabelecida), troca de camada e troca de fonte do professor. O keyframe periódico para
  todos os alunos deixa de existir (C-5906), e o limitador por camada segue C-5906.
- RF-5909: o servidor deixa de enviar ao professor o REMB fixo de 8 Mbps junto com cada PLI; os limites de taxa do
  professor passam a ser os da camada (RF-5910).

### Simulcast e camada por aluno

- RF-5910: com navegador do professor que aceite simulcast, o app publica o vídeo em 3 camadas (`f`, `h`, `q`) com os
  perfis de C-5901. A camada `f` mantém a resolução de captura, o FPS escolhido e a taxa máxima atual. Sem suporte a
  simulcast, ou com o fallback de C-5902, o app publica como hoje, numa camada só.
- RF-5911: a SFU recebe as camadas do professor e entrega a cada aluno **uma** track de vídeo contínua, com os pacotes
  de uma camada e SSRC, sequência e timestamp reescritos. A troca de camada só acontece no keyframe da camada de
  destino, e o pedido de keyframe vai só para ela. O SDP do aluno não muda.
- RF-5912: a SFU escolhe a camada de cada aluno pelas regras de C-5903 (banda estimada, perda, RTT e relatório do
  aluno). O aluno entra na camada `h` e sobe para `f` quando as regras permitem. A escolha usa só as camadas que estão
  chegando do professor.
- RF-5913: o app do aluno envia `quality-report` ao servidor a cada 2 s enquanto recebe vídeo, com FPS decodificado,
  quadros recebidos e descartados, congelamentos, perda e resolução. O servidor valida e limita os valores
  (RNF-5907).
- RF-5914: o painel de diagnóstico (058) mostra, por aluno, a camada atual e o motivo da última troca; a API do painel
  ganha os campos `layer` e `layer_reason` nas métricas do aluno.

### Codec

- RF-5915: a feature mede VP8 × H.264 no cenário de referência (C-5908) e registra o resultado numa ADR 0015 proposta.
  O codec padrão não muda nesta feature.

## 6. Requisitos Não Funcionais

- RNF-5901 — sem regressão de qualidade: o aluno com boa rede recebe a camada `f` em 1080p a ≥ 58 FPS (perfil de 60
  FPS) ou ≥ 29 FPS (perfil de 30 FPS), e a taxa máxima da camada `f` é a mesma de hoje (6 ou 4 Mbps). No loadtest com
  40 alunos, o p95 de encaminhamento não piora mais que 10% em relação à 058 (60 FPS: 7,58 ms; 30 FPS: 17,35 ms).
- RNF-5902 — CPU do professor: no hardware de referência (C-5908), a camada `f` mantém ≥ 58 FPS enviados a 60 FPS sem
  `qualityLimitationReason = cpu` por mais de 5% do tempo; senão, vale o fallback de C-5902.
- RNF-5903 — troca de camada: concluída em até 2 s depois da decisão, sem quadro corrompido no aluno, porque só troca
  em keyframe.
- RNF-5904 — log: as amostras do professor saem a cada 10 s, e os avisos do Pion repetidos são agregados (no máximo
  uma linha igual por 10 s); nada de SDP completo, token, chave de host ou IP de outro aluno.
- RNF-5905 — dependências: nenhuma dependência nova; o estimador de banda vem do `github.com/pion/interceptor` já
  presente no `go.mod`.
- RNF-5906 — estado em memória (ADR 0005): camada, estimativas e relatórios vivem só enquanto a sala existe.
- RNF-5907 — segurança: só o aluno envia `quality-report`, e só sobre si mesmo; valores fora de faixa são truncados
  ou descartados, e o relatório nunca afeta outro aluno. Só o servidor envia `publisher-renegotiate`, e só ao
  professor da sala.

## 7. Regras de Negócio

- RN-5901: a camada de um aluno nunca muda a de outro aluno nem a codificação do professor.
- RN-5902: o servidor pede no máximo o número de renegociações de C-5904 por publicação.
- RN-5903: sem simulcast, o comportamento de vídeo é o de hoje, mais as correções de RF-5904 a RF-5909.

## 8. Estados e Erros

| Estado | Evento | Resultado esperado |
|---|---|---|
| Professor publicando, sem vídeo na SFU | prazo de C-5904 sem vídeo | `publisher-renegotiate`; app refaz a publicação; log |
| Renegociações esgotadas | ainda sem vídeo | log de aviso; comportamento atual (alunos em `waiting`) |
| Aluno com mídia conectada | WebSocket cai e volta | mídia mantida; sem keyframe novo |
| Aluno com mídia `disconnected` > C-5905 ou `failed` | — | ICE restart na mesma conexão; se falhar, recria |
| Aluno na camada `f` | perda/banda/FPS piores que C-5903 | desce para `h` (ou `q`) no próximo keyframe da camada |
| Aluno em camada menor | estável pelo tempo de C-5903 | sobe uma camada |
| Camada escolhida parou de chegar do professor | — | troca para a camada mais próxima que está chegando |
| `quality-report` inválido | — | descartado; sem erro ao aluno |

## 9. Edge Cases

- O professor captura uma tela menor que 1080p ou uma janela: as camadas usam escala relativa à captura (C-5901).
- O navegador do professor entrega menos de 3 camadas, por resolução pequena ou CPU: a SFU usa as que chegam.
- O professor troca de fonte (`replaceTrack`) ou alterna 30/60 FPS: as camadas continuam, e os parâmetros são
  reaplicados às 3 codificações.
- O professor pausa a transmissão: o vigia de RF-5905 não dispara.
- Aluno no celular: recebe a camada que a banda e o relatório permitirem; nada muda na interface.
- Vários alunos entram juntos: cada entrada pede no máximo um keyframe, e o limitador de C-5906 agrupa os pedidos.
- O aluno reconecta com outra aba e mesma matrícula: vale a sessão única (ADR 0010).

## 10. Dados/Contratos impactados

- `spec-kit/specs/001-screen-share-core/contracts/signaling.md` (só adições):
  - `publisher-renegotiate` (servidor→professor): `{ "attempt": number, "reason": "no-video" }`;
  - `quality-report` (aluno→servidor): campos de RF-5913;
  - `subscribe-request` com o campo opcional `ice_restart: boolean`;
  - oferta do professor pode conter `a=simulcast` e `a=rid` (RIDs `f`, `h`, `q`).
- `spec-kit/specs/058-painel-de-diagnostico/contracts/ops-api.md`: `layer` (`"f"|"h"|"q"|""`) e `layer_reason`
  (texto curto) nas métricas por aluno.
- `packages/types/src/index.ts`: tipos dos eventos novos.
- Espelho `docs/requirements/**`: notas em RF005, RF025 e RNF009 (C-5907).

## 11. Critérios de Sucesso

- e2e do aluno: 10 rodadas seguidas de `npx playwright test --retries=0` sem falha (critério da #187).
- Loadtest com 40 alunos a 30 e 60 FPS dentro de RNF-5901, mais um cenário com 25% dos alunos com perda e banda
  limitada simuladas, em que os limitados descem de camada e os outros ficam em `f`.
- Aula real no cenário de referência (Wi-Fi, tela cheia, 60 FPS, 15+ alunos), comparada com 10/12:
  - quedas de sinalização de aluno: menos de 25% das 235 de 10/12, para o mesmo número de alunos e duração;
  - alunos de boa rede exibindo ≥ 55 FPS (antes 11–15 FPS);
  - congelamentos por aluno de boa rede ≤ 2 por aula (antes 37 no aluno do dump);
  - nenhuma publicação sem vídeo na SFU depois das renegociações.

Todas são metas, a declarar como atendidas só com a medição (Princípio IV).

## 12. Perguntas que bloqueiam a implementação

- [ ] Nenhuma
- [x] Há ambiguidades que precisam de `clarify.md`
