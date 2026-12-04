# Plan: Painel de Diagnóstico

Feature: `058-painel-de-diagnostico`
Status: READY
Spec: `./spec.md`
Clarify: `./clarify.md` (C-5801 a C-5814)
Contracts: `./contracts/ops-api.md`, `./contracts/signaling-moderation.md`
ADR: `spec-kit/docs/adrs/0013-painel-de-diagnostico.md`

## 1. Summary

```text
desktop (main) ── Ctrl+Shift+Alt+F12 na janela principal ──► POST /auth/ops-token (X-MLab-Host-Key, loopback)
      └─► janela própria em http://127.0.0.1:<porta>/<token>/ ──► POST /<token>/api/setup ──► MLAB_OPS_FILE

navegador (LAN) ──► /<painel>/            ops.Handler.Wrap(fallback)
                     ├─ api/login ─► pré-PIN ─► api/pin ─► JWT admin (30 min)
                     └─ api/* ─► ops.Service ──► signaling.Handler (Moderator: snapshot e comandos no hub)
                                              ├─► webrtc.SFUService.SubscriberStats / CloseSubscriber
                                              ├─► ops.LogBuffer (log.SetOutput MultiWriter)
                                              └─► ops.Audit (eventos do join, do hub e do painel)
qualquer outro caminho/recusa ──► fallback (spaHandler ou redirecionamento do Vite), sem diferença
```

### Backend (`apps/backend`)

1. `internal/ops/credentials.go`: `CredentialStore` (arquivo JSON `{version, generation, name_hash, password_hash,
   pin_hash, panel_path}`; hash = `argon2id$v=19$m=65536,t=2,p=1$<sal>$<hash>` em base64 RawStd); `Load`, `Save`
   (grava em arquivo temporário + rename, `0600`), `Verify{Name,Password,PIN}` (`subtle.ConstantTimeCompare`),
   `PanelPath`, `Generation`.
2. `internal/ops/setup_token.go`: token de cadastro (32 bytes, 5 min, uso único, um por vez) sob mutex.
3. `internal/ops/limiter.go`: falhas por IP (janela de 15 min, 5 falhas → bloqueio 15 min) e tentativas de PIN por
   pré-PIN (3). Limpeza preguiçosa nas consultas.
4. `internal/ops/logbuffer.go`: anel de 2.000 linhas com `seq`, `io.Writer` seguro entre goroutines.
5. `internal/ops/audit.go`: anel de 2.000 eventos por sala; `Record(roomID, Event)`, `Events(roomID)`,
   `Drop(roomID)`.
6. `internal/ops/useragent.go`: `ParseUserAgent(ua) (browser, os string)` para Edge, Chrome, Firefox, Safari, Opera,
   Samsung Internet; Windows, macOS, Linux, Android, iOS, ChromeOS. Sem dependência.
7. `internal/ops/clientip.go`: `ClientIP(r, trustForwarded bool)` e `IsLoopback(r)`. `trustForwarded` =
   `NGROK_URL`/`PUBLIC_URL` configurados. Reusado pelo `join` e pelo `serveWS` via função injetada.
8. `internal/ops/handler.go`: `Handler.Wrap(fallback http.Handler) http.Handler` decide pelo primeiro segmento:
   token de cadastro válido → páginas/`api/setup`; caminho do painel → páginas/`api/*`; senão `fallback`. Também
   registra `POST /auth/ops-token` no mux (recusa → `fallback`). Páginas vêm de `OPS_WEB_DIR` (`http.FileServer` com
   `os.Root`, como `isWebFile`).
9. `internal/ops/service.go` + `export.go`: casos de uso do painel sobre a interface `Moderator` (abaixo) e
   `MetricsSource`; CSV/JSON com `encoding/csv` (separador `;`, BOM).
10. `internal/auth`: `RoleAdmin`; `AdminMapClaims(generation int, ttl)`. Nenhuma rota existente muda.
11. `internal/signaling`:
    - `Client` ganha `ip`, `userAgent`, `connectedAt`; `newClient` recebe os dois do `serveWS`.
    - `serveWS` recusa papel ≠ professor/aluno com `403` (RF-5833).
    - `Hub` ganha `commands chan func()` tratado na `run` e `exec(fn) bool` (espera a execução ou `done`).
    - Estado de moderação no hub: `bannedStudents`, `bannedIPs`, `mutedUntil map[matrícula]time.Time`, `locked`,
      `chatPaused`, `notice`; `release()` limpa. Ban e lock são lidos pelo `join` com `moderationMu` (como
      `studentsMu`).
    - `onRegister`: banido → `closeWithCode(4003)` e `return`; envia `chat-paused`, `moderator-notice`, `chat-muted`
      quando houver; avisa `onAudit(connect)`.
    - `onUnregister`: `onAudit(disconnect)`.
    - `onChatMessage`: aluno silenciado → `CHAT_MUTED`; chat pausado e aluno → `CHAT_PAUSED`.
    - Comandos: `Kick`, `Ban/Unban`, `Mute/Unmute`, `DeleteMessage`, `SetLocked`, `SetChatPaused`, `SetNotice`,
      `Snapshot` (cópia de participantes, mensagens públicas, bans, flags).
    - `ChatRecvPayload.Deleted bool \`json:"deleted,omitempty"\``.
    - `Handler` implementa `ops.Moderator` por `roomID` e expõe `ModerationChecker` para o `join`.
12. `internal/room`: `handleJoin` ganha `SetModerationChecker(func(roomID, studentID, ip string) (banned, locked
    bool))` e `SetJoinAudit(func(roomID, name, studentID, ip, ua string))`, no padrão de `SetStudentConnectedChecker`.
    `403`s na ordem do contrato. `ListActiveRooms` no store (somente leitura) para o painel, se não existir.
13. `internal/webrtc`: por subscriber, `lastRR` (fração perdida, jitter) gravado no laço RTCP existente do vídeo;
    `SubscriberStats(roomID) map[string]Stats` (estado, RTT do par ICE nomeado via `GetStats`, bitrate por delta de
    `BytesSent` do transporte); `CloseSubscriber(roomID, subscriberID)`.
14. `cmd/server/main.go`: `log.SetOutput(io.MultiWriter(logOut, logBuffer))`; monta `ops` só com `MLAB_OPS_FILE`;
    liga callbacks (auditoria, moderação, IP); embrulha o handler de `/` (SPA ou Vite) com `opsHandler.Wrap`;
    `SetRoomClosedListener` também chama `audit.Drop`.

### Log do app do professor (C-5816)

- `apps/desktop/src/main/windowLog.ts`: `formatWindowLog(level, message)` puro (filtra aviso/erro e prefixos de
  transmissão, mascara `token=` e a chave de host) e o registro no `console-message` da janela principal, gravando
  pelo `logApp` do `main.ts`. `MLAB_APP_LOG_FILE` aponta para `userData/logs/mlab-main.log` no `buildBackendEnv`.
- `useWebRTCPublisher.ts`: `console.info` com `[WebRTC Publisher]` nas mudanças de estado da conexão e do WebSocket.
- `internal/ops/applog.go`: lê o fim do arquivo (até 1 MiB) e devolve as últimas 2.000 linhas numeradas;
  `service.go` escolhe a fonte por `source`.

### Log dos alunos (C-5818)

- `signaling/client.go`: o `readPump` classifica o fim da leitura (fechamento pelo navegador com o código, tempo
  esgotado do ping, erro de rede) em `leaveReason` antes de avisar o hub.
- `signaling/hub.go`/`moderation.go`: o `disconnect` da auditoria leva o motivo (4001, 4003 e o `leaveReason`); a
  conexão substituída e o encerramento da sala também são registrados.
- `room/handler.go`: o `JoinAuditFunc` passa a receber o tipo (`join` ou `refused`) e o motivo da recusa.
- `ops/export.go`: `kind=students`.

### Desktop (`apps/desktop`)

15. `src/main/opsShortcut.ts`: `isOpsShortcut(input)` puro + `openOpsSetup({port, hostKey})` (fetch do token no main,
    `BrowserWindow` sem preload, `sandbox`, `contextIsolation`, `nodeIntegration: false`, menu oculto, navegação
    restrita à origem `http://127.0.0.1:<porta>`, `setWindowOpenHandler` → deny).
16. `src/main/main.ts`: `webContents.on('before-input-event')` da janela principal chama `isOpsShortcut`; passa
    `MLAB_OPS_FILE` (`userData/ops.json`) e `OPS_WEB_DIR` (`resources/web-ops` ou `../web/dist-ops`) ao
    `buildBackendEnv`.
17. `src/main/backendManager.ts`: `BackendEnvInput` com `opsFile?` e `opsWebDir?`.
18. `package.json`: `extraResources` `../web/dist-ops` → `web-ops`.
19. Renderer: `useWebRTCPublisher.ts` trata `chat-message-deleted`, `deleted` no histórico, `chat-paused`,
    `moderator-notice`; `pages/Room.tsx` mostra mensagem apagada, aviso fixado e "O chat dos alunos está pausado".

### Web do aluno (`apps/web`)

20. `useWebRTCSubscriber.ts`: close `4003` → estado `removed`, sem reconexão; trata `chat-message-deleted`,
    `chat-muted`, `chat-paused`, `moderator-notice`, `CHAT_MUTED`/`CHAT_PAUSED`.
21. `pages/Room.tsx`: `onLeave("Você foi removido pelo moderador da transmissão")` em `removed`; campo do chat
    desabilitado com os textos; mensagem apagada; aviso fixado.

### Painel (`apps/web/src/ops`, entrada própria)

22. `ops.html` + `vite.ops.config.ts` (`base: './'`, `outDir: 'dist-ops'`, `emptyOutDir`), `build` do web roda os dois
    builds. React sem roteador: o primeiro segmento do caminho é a base da API.
23. Telas: cadastro (nome, senha, confirmação, PIN → mostra o caminho com "copiar"); login; PIN; painel com salas,
    tabela de participantes (IP, navegador, sistema, tempo, métricas, ações com confirmação), chat público com apagar,
    controles da sala, aviso, log (filtro por texto), auditoria, exportação. JWT só em memória; ao expirar, volta ao
    login. Cabeçalho com o tempo restante e "Renovar sessão"; alerta a 5 min com nome, senha e PIN pelas mesmas rotas,
    trocando o JWT sem perder o estado (RF-5834, C-5815).
24. Teste `apps/web/src/ops/bundle.test.ts`: depois do build, nenhum arquivo de `dist/` contém os marcadores do painel
    (`api/setup`, `api/pin`, `chat-pause`, textos das telas).

## 2. Technical Context

| Item | Decisão | Ref |
|---|---|---|
| Hash | argon2id (`golang.org/x/crypto/argon2`), m=64 MiB, t=2, p=1, sal 16 bytes, chave 32 bytes | RNF-5804, ADR 0013 §7 |
| Nome também em hash | o nome é parte da credencial; comparar hash evita guardar quem é o operador | RF-5801 |
| Invalidação de sessão | claim `sid` = `generation` do arquivo; recadastro incrementa | RF-5804 |
| Fallback | `Wrap` delega ao mesmo `http.Handler` de `/` | RF-5810 |
| Concorrência no hub | comandos por canal executados na `run`; leituras do `join` por mutex próprio | RNF-5803 |
| Métricas | `pc.GetStats()` (par ICE, transporte) + Receiver Report do laço RTCP já existente | C-5809 |
| Atualização | polling de 2 s | C-5812 |
| Atalho | `before-input-event` na janela principal | C-5813 |
| Nomes | `ops`, `MLAB_OPS_FILE`, `OPS_WEB_DIR`, `dist-ops`, `web-ops` | C-5814 |
| Testes Go | `internal/ops/*_test.go`, `signaling/hub_moderation_test.go`, `room_test.go`, `webrtc`, `cmd/server` smoke A20 | spec §11 |
| Versão | MINOR via `npm run bump -- minor` | C-5814 |

## 3. Risks / Failure Modes

| Risco | Impacto | Mitigação |
|---|---|---|
| Resposta do painel diferente do fallback | descobre o painel | teste byte a byte por método e caminho (T5808) |
| `admin` aceito no WS ou em rota do professor | escalada de papel | RF-5833, testes de segurança (T5805, T5808) |
| Bundle do painel servido pelo SPA do aluno | descobre o painel | `dist-ops` fora de `dist`; teste do build (T5814) |
| argon2 lento demais em máquina fraca | login lento | parâmetros medidos no teste de benchmark; ajustar em `credentials.go` |
| Força bruta distribuída por vários IPs | PIN de 4 dígitos | bloqueio por pré-PIN (3) exige senha válida antes do PIN; registrado na ADR |
| Comando bloqueando o hub | sala trava | `exec` espera `done`; comandos sem E/S |
| Ban por IP compartilhado | derruba turma | painel mostra quantos compartilham o IP e pede confirmação |
| Log com segredo | vazamento | nenhum `log.Printf` com corpo de requisição do painel; teste que busca valores no buffer |
| Conflito de versão com outro PR | `version:check` falha | rebase e novo bump |

## Scope Lock

### IN

- credencial em arquivo, token de cadastro, entrada em dois passos, bloqueio, fallback;
- visão de salas, participantes, IP/UA, métricas, chat público, log, auditoria, exportação;
- moderação: remover, banir, silenciar, apagar, trancar, pausar, aviso;
- efeitos no web do aluno e no app do professor;
- atalho e janela de cadastro no app do professor;
- bundle próprio do painel e empacotamento;
- contratos, espelho `RF009`, notas nas ADRs 0004/0005/0006 e na spec 003;
- testes e incremento MINOR.

### OUT

- mensagens privadas no painel; FPS do aluno; estatísticas enviadas pelo navegador;
- persistência além do arquivo de credencial; várias contas; troca de senha pelo painel; e-mail;
- mudança no fluxo de entrada do professor ou do aluno além dos `403` e do `4003`;
- WebSocket próprio do painel; HTTPS; mudança na SFU além de leitura de estatística e fechamento de subscriber.

### Allowed Paths

- `apps/backend/internal/ops/**` (novo)
- `apps/backend/internal/auth/model.go`, `apps/backend/internal/auth/jwt.go`, `apps/backend/internal/auth/*_test.go`
- `apps/backend/internal/signaling/client.go`, `hub.go`, `handler.go`, `message.go`, `moderation.go` (novo),
  `apps/backend/internal/signaling/*_test.go`
- `apps/backend/internal/room/handler.go`, `store.go`, `model.go`, `apps/backend/internal/room/*_test.go`
- `apps/backend/internal/webrtc/room.go`, `sfu.go`, `stats.go` (novo), `apps/backend/internal/webrtc/*_test.go`
- `apps/backend/cmd/server/main.go`, `apps/backend/cmd/server/*_test.go`, `scripts/smoke-report.js`
- `apps/backend/go.mod`, `apps/backend/go.sum`
- `apps/desktop/src/main/windowLog.ts` (novo), `windowLog.test.ts` (novo)
- `apps/desktop/src/main/opsShortcut.ts` (novo), `opsShortcut.test.ts` (novo), `main.ts`, `backendManager.ts`,
  `backendManager.test.ts`, `apps/desktop/package.json` (só `extraResources`, e versão na T5816)
- `apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`, `apps/desktop/src/renderer/pages/Room.tsx` e seus testes
- `apps/web/src/hooks/useWebRTCSubscriber.ts`, `apps/web/src/pages/Room.tsx` e seus testes
- `apps/web/src/ops/**` (novo), `apps/web/ops.html` (novo), `apps/web/vite.ops.config.ts` (novo),
  `apps/web/package.json` (scripts; versão na T5816), `apps/web/tsconfig.json` (incluir `ops`)
- `packages/types/src/index.ts`
- `turbo.json` (saída `dist-ops/**`), `.gitignore` (`dist-ops/`)
- `spec-kit/specs/058-painel-de-diagnostico/**`
- `spec-kit/specs/001-screen-share-core/contracts/signaling.md`, `spec-kit/specs/001-screen-share-core/contracts/room-api.md`
- `spec-kit/specs/003-classroom-interaction/spec.md` (nota cruzada)
- `spec-kit/docs/adrs/0004-*.md`, `0005-*.md`, `0006-*.md` (nota apontando para a 0013)
- `docs/requirements/functionals/RF009-chat-de-texto-em-tempo-real.md`
- só na T5816, via `npm run bump`: `package.json`, `package-lock.json`, `apps/*/package.json`, `packages/*/package.json`

### Prohibited Paths

- `apps/backend/internal/chat/**`, `apps/backend/internal/room/files.go`, `mdns*.go`, `network.go`, `origin.go`
- `apps/backend/internal/auth/handler.go`, `apps/backend/internal/auth/middleware.go`
- `apps/backend/cmd/server/lifecycle*.go`
- `apps/desktop/src/main/preload.ts`, `hostKey.ts`, `annotationOverlayWindow.ts`, `nativeWindowTracker.ts`,
  `apps/desktop/src/renderer/**` fora dos dois arquivos listados
- `apps/web/src/pages/Join.tsx`, `apps/web/src/App.tsx`, `apps/web/src/services/**`, `apps/web/index.html`,
  `apps/web/vite.config.ts`
- `packages/ui/**`
- `.github/**`, `spec-kit/.specify/**`, `spec-kit/docs/adrs/0013-*.md` (já aprovada)

### Dependencies

- `golang.org/x/crypto` (já no `go.sum`, de indireta para direta) — ADR 0013 §7.
- Existentes: Go stdlib, `golang-jwt/jwt/v5`, `gorilla/websocket`, `pion/webrtc/v3`, `pion/rtcp`; React, Vite,
  Vitest, Testing Library, Electron.
- Nenhuma dependência npm nova.

### Non-Goals

- impedir quem está na máquina do professor de recadastrar;
- proteger as credenciais em trânsito sem HTTPS (risco aceito na ADR 0013);
- detectar contas falsas ou vários alunos no mesmo IP automaticamente;
- guardar histórico depois de a sala fechar.

## 4. Constitution Check

- [x] Princípio I: spec READY, clarify CLOSED, ADR 0013 aprovada.
- [x] Princípio II: toda ação decidida e autorizada no servidor; papel `admin` próprio; testes de autorização.
- [x] Princípio III: SFU segue encaminhando; só leitura de estatística e fechamento de subscriber.
- [x] Princípio IV: métricas exibidas como leitura, sem declarar meta de desempenho.
- [x] Princípio V: `ops-api.md` e `signaling-moderation.md` antes do código (T5801); contratos da 001 atualizados.
- [x] Princípio VI: Scope Lock e paths por task.
- [x] Princípio VII: polling em vez de segundo WebSocket; um pacote `ops`; interfaces com consumidor real.
- [ ] Princípio VIII: converge ao final (T5816).

## 5. Decision Log

| Data | Decisão | Ref |
|---|---|---|
| 2026-12-04 | Rota oculta, credencial em arquivo com hash, cadastro pelo app do professor | C-5801 a C-5803, ADR 0013 |
| 2026-12-04 | Todas as salas; textos do responsável; ban até a sala fechar; bloqueio progressivo | C-5804 a C-5807 |
| 2026-12-04 | Extras: ban/silêncio, controle da sala, métricas, auditoria/exportação | C-5808 |
| 2026-12-04 | Sem FPS; só mensagens públicas; remover × banir; polling; atalho em foco | C-5809 a C-5813 |
| 2026-12-04 | Nomes `ops`; IDs `58xx`; versão MINOR | C-5814 |
| 2026-12-04 | Renovação da sessão com alerta a 5 min, credencial pedida de novo | C-5815 |
| 2026-12-04 | Log do app do professor com os eventos da transmissão no painel | C-5816 |
| 2026-12-04 | Baixar o log (backend ou app) em .txt | C-5817 |
| 2026-12-04 | Log dos alunos com o motivo de cada saída e as recusas, exportável | C-5818 |
