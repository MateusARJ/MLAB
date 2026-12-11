# Contract: API do Painel de Diagnóstico

Status: READY
Feature: `058-painel-de-diagnostico`
ADR: 0013

## Purpose

Cadastro da credencial, entrada em dois passos e operações do painel (visão, moderação, exportação).

## Producer / Consumer

- Producer: backend Go (`apps/backend/internal/ops`).
- Consumers: app desktop (só `POST /auth/ops-token`, processo main) e o bundle do painel (`apps/web/src/ops`).

## Transport

HTTP/JSON. `<token>` é o token de cadastro (RF-5802); `<painel>` é o caminho guardado no arquivo (RF-5804). Os dois
são segmentos únicos de caminho em base64url, sem `/`.

## Fallback (RF-5810)

Toda recusa marcada como **fallback** é respondida pelo mesmo handler que trataria o caminho se o painel não existisse
(SPA do aluno, ou redirecionamento do Vite no modo de desenvolvimento). Nenhum header, status ou corpo próprio.

---

## POST /auth/ops-token

- **Condições:** `X-MLab-Host-Key` válido (comparação em tempo constante) **e** `RemoteAddr` loopback **e** sem
  `X-Forwarded-For` **e** `MLAB_OPS_FILE` configurado. Senão: fallback.
- **Response 200:** `{"token": "<base64url 43>", "expires_at": "<RFC 3339>"}`. Válido por 5 min, uso único; um token
  novo invalida o anterior.

## GET /\<token\>/ e GET /\<token\>/assets/*

- **Condições:** token válido, não usado, não vencido; loopback sem `X-Forwarded-For`. Senão: fallback.
- **Response 200:** `ops.html` / arquivos de `dist-ops`. `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
  `X-Frame-Options: DENY`.

## POST /\<token\>/api/setup

- **Condições:** as do `GET /<token>/`.
- **Request:** `{"name": "...", "password": "...", "pin": "1234"}`.
- **Validação:** `name` 3–64 caracteres após trim; `password` 10–128; `pin` `^[0-9]{4}$`.
- **Response 200:** `{"panel_path": "/<painel>/"}`. Consome o token e invalida as sessões do painel abertas.
- **Response 400:** `{"error": "...", "field": "name|password|pin"}`. O token continua válido.
- **Response 500:** `{"error": "Não foi possível gravar a credencial."}`.

## GET /\<painel\>/ e GET /\<painel\>/assets/*

- **Condições:** credencial cadastrada e caminho igual ao do arquivo. Senão: fallback.
- **Response 200:** `ops.html` / arquivos de `dist-ops`, com os headers do cadastro. Não exige sessão: a tela de login
  é a própria página.

## POST /\<painel\>/api/login

- **Request:** `{"name": "...", "password": "..."}`.
- **Response 200:** `{"pre_token": "<base64url>", "expires_in": 120}`.
- **Response 401:** `{"error": "Acesso negado."}`.
- **Response 429:** `{"error": "Acesso negado."}` com o IP bloqueado (5 falhas em 15 min → 15 min).

## POST /\<painel\>/api/pin

- **Request:** `{"pre_token": "...", "pin": "1234"}`.
- **Response 200:** `{"token": "<JWT>", "expires_at": "<RFC 3339>"}`. JWT HS256 com `sub` = `ops`, `role` = `admin`,
  `sid` = geração da credencial, `exp` = 30 min.
- **Response 401:** `{"error": "Acesso negado."}`. O 3º erro do mesmo `pre_token` o invalida.
- **Response 429:** como no login.

### Renovação (RF-5834)

Login e PIN também servem para renovar: com uma sessão ainda válida, o painel chama as mesmas duas rotas e troca o JWT
na memória pelo novo. Não há rota de renovação sem credencial. As falhas contam para o bloqueio por IP.

## Rotas autenticadas

Header `Authorization: Bearer <JWT admin>` com `sid` igual à geração atual. Senão: fallback. Sala inexistente ou fechada:
`404 {"error": "sala não encontrada"}`. Participante inexistente: `404 {"error": "participante não encontrado"}`.

### GET /\<painel\>/api/rooms

```json
{"rooms": [{"room_id": "...", "title": "...", "professor_name": "...", "status": "publishing",
  "created_at": "...", "students_connected": 12, "locked": false, "chat_paused": false}]}
```

### GET /\<painel\>/api/rooms/{roomId}

```json
{
  "room": {"room_id": "...", "title": "...", "professor_name": "...", "status": "publishing", "created_at": "...",
           "locked": false, "chat_paused": false, "notice": ""},
  "participants": [{
    "participant_id": "...", "role": "aluno", "name": "...", "student_id": "...",
    "ip": "192.168.0.23", "user_agent": "...", "browser": "Chrome 131", "os": "Windows 10/11",
    "connected_at": "...", "muted_until": "", "muted": false,
    "metrics": {"connection_state": "connected", "rtt_ms": 4.2, "bitrate_kbps": 2810, "packet_loss": 0.01,
                "jitter_ms": 1.3, "layer": "f", "layer_reason": "stable"}
  }],
  "messages": [{"message_id": "...", "name": "...", "student_id": "...", "role": "aluno", "content": "...",
                "sent_at": "...", "pinned": false, "deleted": false}],
  "bans": {"student_ids": ["..."], "ips": ["..."]}
}
```

- `muted_until` vazio + `muted: true` = até a sala fechar. `metrics` é `null` sem `PeerConnection`.
- `layer` (059): camada de vídeo entregue ao aluno, `"f"`, `"h"`, `"q"`, ou `""` sem vídeo. `layer_reason`: motivo da
  última troca (`bandwidth`, `loss`, `decode`, `freeze`, `stable`, `unavailable`), ou `""` antes da primeira. Sem
  simulcast, `layer` é `"f"`.

### GET /\<painel\>/api/rooms/{roomId}/audit

`{"events": [{"at": "...", "kind": "join|connect|disconnect|refused|kick|ban|unban|mute|unmute|delete|lock|unlock|pause|resume|notice", "actor": "aluno|professor|ops", "name": "...", "student_id": "...", "ip": "...", "detail": "..."}]}`

### GET /\<painel\>/api/logs?source=backend|app&after=\<seq\>

`{"lines": [{"seq": 101, "text": "..."}], "last": 101}`. Até 2.000 linhas; `after` ausente = todas.

- `source=backend` (padrão): log do backend em memória (RF-5816).
- `source=app`: fim do `mlab-main.log` do app do professor (`MLAB_APP_LOG_FILE`), até 1 MiB; `seq` = posição (em bytes) do
  início da linha no arquivo, mais 1. Sem o arquivo: `{"lines": [], "last": 0}` (RF-5836).
- Outro valor de `source`: `400`.

### GET /\<painel\>/api/logs/export?source=backend|app

`200` com `Content-Type: text/plain; charset=utf-8` e
`Content-Disposition: attachment; filename="log-<source>-<AAAAMMDD-HHMM>.txt"`: as linhas da fonte, uma por linha
(`\n`). Fonte sem linhas: corpo vazio. `source` inválido: `400` (RF-5838).

### GET /\<painel\>/api/rooms/{roomId}/export?kind=presence|chat|audit|students&format=csv|json

`students` (RF-5841): eventos dos alunos (`join`, `connect`, `disconnect`, `refused`) e as ações do painel sobre
eles, ordenados por aluno e hora: aluno, matrícula, quando, evento, motivo, IP. `detail` de `disconnect` e `refused`
traz o motivo (RF-5839, RF-5840).


`Content-Disposition: attachment; filename="<kind>-<roomId>-<AAAAMMDD-HHMM>.<ext>"`. CSV UTF-8 com BOM, separador `;`.
Parâmetros inválidos: `400`.

### POST /\<painel\>/api/rooms/{roomId}/participants/{pid}/kick

`{"ban": false}` → `204`. Alvo que não é aluno → `400`.

### POST /\<painel\>/api/rooms/{roomId}/bans · DELETE /\<painel\>/api/rooms/{roomId}/bans

`{"student_id": "...", "ip": "..."}` (ao menos um) → `204`. POST também remove os conectados atingidos. Vazio → `400`.

### POST /\<painel\>/api/rooms/{roomId}/participants/{pid}/mute · DELETE .../mute

POST `{"minutes": 5|15|60|0}` → `204` (0 = até a sala fechar). DELETE → `204`. Alvo não aluno ou minutos inválidos →
`400`.

### DELETE /\<painel\>/api/rooms/{roomId}/messages/{messageId}

`204`. Mensagem pública inexistente → `404 {"error": "mensagem não encontrada"}`.

### POST /\<painel\>/api/rooms/{roomId}/lock · /chat-pause · /notice

- `lock`: `{"locked": true|false}` → `204`.
- `chat-pause`: `{"paused": true|false}` → `204`.
- `notice`: `{"text": "..."}` (0–300 caracteres; vazio remove) → `204`; acima de 300 → `400`.

## Authorization

- Só o papel `admin` acessa as rotas autenticadas; o JWT `admin` não vale nas rotas do professor, de arquivos nem no
  WebSocket (RF-5833).
- Nenhum valor de credencial, token ou JWT é registrado em log ou auditoria.

## Compatibility

Rotas novas; nenhuma rota existente muda de comportamento para professor ou aluno, exceto o `403` do `join`
(`contracts/signaling-moderation.md` e `001/contracts/room-api.md`).
