# Contract: Sinalização de mídia — renegociação, reinício de ICE, simulcast e relatório de qualidade

Feature: `059-estabilidade-da-transmissao`
ADR: `spec-kit/docs/adrs/0014-simulcast-e-camada-por-aluno.md`
Transporte: o mesmo WebSocket de sinalização de `001-screen-share-core/contracts/signaling.md`.

Todas as mudanças são **adições**: nenhum campo existente muda de tipo nem passa a ser obrigatório (RNF da 001,
seção Compatibility).

## Producer / Consumer

| Mensagem | Produtor | Consumidor |
|---|---|---|
| `publisher-renegotiate` | servidor (hub) | app do professor (`useWebRTCPublisher`) |
| `subscribe-request` com `ice_restart` | web do aluno (`useWebRTCSubscriber`) | servidor (hub + SFU) |
| `quality-report` | web do aluno (`useWebRTCSubscriber`) | servidor (hub + escolha de camada) |
| `offer` do professor com simulcast | app do professor | servidor (SFU) |

## Servidor → Professor

### `publisher-renegotiate`

```json
{ "type": "publisher-renegotiate", "payload": { "attempt": 1, "reason": "no-video" } }
```

- Enviado quando a mídia do professor está `connected` e nenhum vídeo chegou à SFU em 5 s (C-5904), com a
  transmissão não pausada.
- `attempt`: 1 ou 2; no máximo 2 por publicação (RN-5902). O contador zera quando o vídeo chega (`stream-started`).
- `reason`: hoje sempre `"no-video"`; o cliente deve aceitar outros valores e tratá-los igual.
- O professor responde refazendo a publicação com a mesma captura (`publish-request` → `offer`), como numa
  publicação nova.
- Vindo de um cliente, o hub ignora a mensagem.

## Aluno → Servidor

### `subscribe-request` com reinício de ICE

```json
{ "type": "subscribe-request", "payload": { "ice_restart": true } }
```

- `ice_restart` é opcional (`false` por padrão). Com `true`, o servidor gera uma `offer` com ICE restart na
  **mesma** conexão de mídia do aluno, sem trocar as tracks, e a envia pelo `offer` de sempre. O aluno responde com
  `answer` na mesma `RTCPeerConnection`.
- Sem conexão de mídia existente no servidor, o pedido vira uma assinatura normal.
- Disparo no cliente (C-5905): 3 s em `disconnected`, ou na hora em `failed`; espera 10 s por `connected` antes de
  recriar a conexão.

### `quality-report`

```json
{
  "type": "quality-report",
  "payload": {
    "fps": 57, "frames_received": 18234, "frames_decoded": 18210, "frames_dropped": 12,
    "freeze_count": 0, "packets_lost": 31, "packets_received": 120443, "width": 1920, "height": 1080
  }
}
```

- Enviado a cada 2 s enquanto a mídia do aluno está `connected`, a partir de `getStats()` (`inbound-rtp`, `kind=video`).
- Contadores acumulados desde o início da conexão de mídia; o servidor calcula as diferenças.
- Validação no servidor (C-5910):
  - só do papel `aluno`, e o relatório vale para o próprio participante da conexão; o payload não diz de quem é;
  - no máximo 1 por segundo; o excedente é ignorado;
  - inteiros não negativos: `fps` em 0–120, `width`/`height` em 0–7680, contadores até 2³¹;
  - contador menor que o anterior = conexão nova, e a referência zera;
  - campo ausente ou inválido descarta o relatório inteiro, **sem** mensagem de erro.
- Uso: só para escolher a camada do próprio aluno (RN-5901).

## Professor → Servidor: `offer` com simulcast

- Com simulcast (RF-5910), a m-line de vídeo da oferta contém `a=rid:q send`, `a=rid:h send`, `a=rid:f send` e
  `a=simulcast:send q;h;f`, e os pacotes levam as extensões `sdes:mid` e `sdes:rtp-stream-id`.
- Sem simulcast, a oferta é a de hoje. A SFU trata os dois casos.
- O aluno **não** vê mudança: continua recebendo uma `offer` com uma track de vídeo e uma de áudio.

## Keyframes (mudança de comportamento, sem mudança de formato)

- `request-keyframe` do aluno: o aluno deixa de enviá-lo ao conectar, porque o servidor pede um keyframe por conexão
  estabelecida. O envio ao detectar vídeo congelado continua, com o mesmo limite.
- O servidor deixa de pedir keyframe periódico e não envia mais REMB ao professor (C-5906, RF-5909).

## Authorization

- `quality-report` e `subscribe-request.ice_restart`: só `role: aluno`, sobre a própria conexão.
- `publisher-renegotiate`: só o servidor envia, e só ao professor que publica na sala.
