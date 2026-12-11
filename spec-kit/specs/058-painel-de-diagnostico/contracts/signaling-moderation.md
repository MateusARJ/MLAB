# Contract: Sinalização — efeitos da moderação

Status: READY
Feature: `058-painel-de-diagnostico`
Complementa: `001-screen-share-core/contracts/signaling.md`, `001-screen-share-core/contracts/room-api.md`,
`003-classroom-interaction/contracts/signaling-classroom.md`

## Producer / Consumer

- Producer: hub de sinalização (`apps/backend/internal/signaling`) e `join` (`apps/backend/internal/room`).
- Consumers: web do aluno (`apps/web`) e app do professor (`apps/desktop`).

## Close code

| Código | Motivo | Quando | Cliente |
|---|---|---|---|
| `4003` | `Removed By Moderator` | aluno removido ou banido pelo painel; aluno banido que reconecta com token antigo | não reconecta; volta à tela de entrada com "Você foi removido pelo moderador da transmissão" |

## Join (`POST /rooms/{id}/join`, `POST /rooms/{sala}/{prof}/join`)

| Status | Corpo | Quando | Ordem |
|---|---|---|---|
| `403` | `{"error": "Você foi removido pelo moderador da transmissão."}` | matrícula ou IP banidos | depois de sala encontrada e não encerrada; antes do `409` de matrícula em uso |
| `403` | `{"error": "A entrada nesta transmissão está fechada no momento."}` | sala trancada | depois do ban |

## Servidor → Cliente

### `chat-message-deleted` (todos)

```json
{"type": "chat-message-deleted", "payload": {"message_id": "..."}}
```

O cliente troca o conteúdo pelo texto "Mensagem apagada pelo moderador da transmissão" e desfaz a fixação.

### Campo `deleted` em `chat-message` e `chat-history`

`ChatRecvPayload` ganha `deleted: boolean` (omitido quando falso). Mensagem apagada chega no `chat-history` com
`content: ""`, `pinned: false`, `deleted: true`.

### `chat-muted` (só o aluno alvo)

```json
{"type": "chat-muted", "payload": {"muted": true, "until": "<RFC 3339 ou vazio = até a sala fechar>"}}
```

Também enviado no registro do aluno silenciado. `muted: false` desfaz.

### `chat-paused` (todos; e no registro, se pausado)

```json
{"type": "chat-paused", "payload": {"paused": true}}
```

### `moderator-notice` (todos; e no registro, se houver aviso)

```json
{"type": "moderator-notice", "payload": {"text": "..."}}
```

`text` já sanitizado como o chat; vazio remove o aviso.

## Erros (`error`)

| Código | Mensagem | Quando |
|---|---|---|
| `CHAT_MUTED` | `Você está silenciado pelo moderador da transmissão` | aluno silenciado envia `chat-message` |
| `CHAT_PAUSED` | `O chat está pausado pelo moderador da transmissão` | aluno envia `chat-message` com o chat pausado |

## Handshake

`GET /ws/rooms/{roomId}/signal` com JWT de papel diferente de `professor` e `aluno` → `403` sem upgrade.

## Compatibility

Só adições: um close code, dois `403` no `join`, quatro eventos, dois códigos de erro e um campo opcional. Clientes
antigos ignoram eventos desconhecidos (comportamento atual dos dois apps).
