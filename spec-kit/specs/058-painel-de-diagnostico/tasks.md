# Tasks: Painel de Diagnóstico

Feature: `058-painel-de-diagnostico`
Prerequisites: spec/clarify/plan/checklist/analyze aprovados; ADR 0013 aprovada
Status: READY

Regras:
- Backend: `go test ./...` e `go vet ./...` em `apps/backend` (com `-race` quando o ambiente permitir); `gofmt -l` vazio
  nos arquivos alterados.
- Front: `npm run test -w <app>` e `npm run lint` verdes nos apps tocados.
- Um commit atômico por task, com `Ref: T58xx`. Marcar `[x]` só depois dos checks.

### T5801 — Contratos, notas e espelho
[x] T5801
Allowed Paths: `spec-kit/specs/058-painel-de-diagnostico/contracts/**`,
`spec-kit/specs/001-screen-share-core/contracts/signaling.md`,
`spec-kit/specs/001-screen-share-core/contracts/room-api.md`, `spec-kit/specs/003-classroom-interaction/spec.md`,
`spec-kit/docs/adrs/0004-arquitetura-de-seguranca-e-testes-de-seguranca.md`,
`spec-kit/docs/adrs/0005-operacao-lan-offline.md`, `spec-kit/docs/adrs/0006-descontinuacao-do-login-e-sessao-local.md`,
`docs/requirements/functionals/RF009-chat-de-texto-em-tempo-real.md`
Prohibited Paths: `apps/**`, `packages/**`, `spec-kit/docs/adrs/0013-*.md`, `package.json`
Checks:
- [x] `signaling.md` da 001: `4003` na tabela de close codes e referência a `signaling-moderation.md`.
- [x] `room-api.md` da 001: os dois `403` do `join`, na ordem do contrato; só adições (RNF-5805).
- [x] Nota cruzada na 003 (banimento e silenciamento passam à 058) e nas ADRs 0004/0005/0006 (exceções da 0013).
- [x] `RF009`: nota sobre mensagem apagada, silêncio e pausa, apontando para a 058.

### T5802 — Credencial em arquivo (argon2id)
[x] T5802
Depends On: T5801
Allowed Paths: `apps/backend/internal/ops/credentials.go`, `apps/backend/internal/ops/credentials_test.go`,
`apps/backend/go.mod`, `apps/backend/go.sum`
Prohibited Paths: `apps/backend/internal/{auth,room,signaling,webrtc,chat}/**`, `apps/backend/cmd/**`, `apps/web/**`,
`apps/desktop/**`, `packages/**`, `package.json`
Checks:
- [x] Salvar e carregar (RF-5801): arquivo sem texto claro do nome, senha ou PIN; `0600` fora do Windows; gravação atômica.
- [x] Verificação certa/errada de nome, senha e PIN; formato de hash inválido ou arquivo corrompido → erro, sem panic.
- [x] Novo cadastro troca o caminho (22 caracteres base64url) e incrementa `generation`.
- [x] Benchmark de uma verificação registrado no commit (RNF-5804).
- [x] `golang.org/x/crypto` direta no `go.mod`, sem outra dependência nova (RNF-5807).

### T5803 — Utilitários do painel
[x] T5803
Depends On: T5802
Allowed Paths: `apps/backend/internal/ops/setup_token.go`, `limiter.go`, `clientip.go`, `useragent.go`, `logbuffer.go`,
`audit.go` e os respectivos `*_test.go` em `apps/backend/internal/ops/`
Prohibited Paths: `apps/backend/internal/ops/credentials.go`, `apps/backend/internal/{auth,room,signaling,webrtc,chat}/**`,
`apps/backend/cmd/**`, `apps/web/**`, `apps/desktop/**`, `packages/**`, `package.json`
Checks:
- [x] Token de cadastro: uso único, vence em 5 min, um novo invalida o anterior (RF-5802).
- [x] Limitador: 5 falhas em 15 min bloqueiam 15 min; 3 PINs por pré-PIN; tempo controlado por relógio injetável
  (RF-5807, RF-5808).
- [x] `ClientIP`: `RemoteAddr` sem porta; `X-Forwarded-For` só com confiança ligada; `IsLoopback` para IPv4/IPv6.
- [x] `ParseUserAgent`: tabela com UAs reais de Chrome, Edge, Firefox, Safari (macOS/iOS), Opera, Samsung, Android.
- [x] Log buffer: anel de 2.000, `seq` crescente, `after`, uso concorrente (RF-5816).
- [x] Auditoria: anel de 2.000 por sala, `Drop` (RF-5817).

### T5804 — Papel admin no JWT
[x] T5804
Depends On: T5801
Allowed Paths: `apps/backend/internal/auth/model.go`, `apps/backend/internal/auth/jwt.go`,
`apps/backend/internal/auth/auth_test.go`, `apps/backend/internal/auth/auth_security_test.go`
Prohibited Paths: `apps/backend/internal/auth/handler.go`, `apps/backend/internal/auth/middleware.go`,
`apps/backend/internal/{ops,room,signaling,webrtc}/**`, `apps/backend/cmd/**`, `apps/web/**`, `apps/desktop/**`,
`packages/**`
Checks:
- [x] `RoleAdmin = "admin"`; `AdminMapClaims(generation, ttl)` com `sub`, `role`, `sid`, `iat`, `exp`.
- [x] Token `admin` assinado e lido por `ParseToken`; `ClaimRole` devolve `admin`.

### T5805 — Hub: moderação, IP/UA, 4003 e papel no WebSocket
[x] T5805
Depends On: T5804
Allowed Paths: `apps/backend/internal/signaling/client.go`, `hub.go`, `handler.go`, `message.go`, `moderation.go`,
`apps/backend/internal/signaling/*_test.go`
Prohibited Paths: `apps/backend/internal/{ops,room,auth,webrtc,chat}/**`, `apps/backend/cmd/**`, `apps/web/**`,
`apps/desktop/**`, `packages/**`, `package.json`
Checks:
- [x] `serveWS`: papel ≠ professor/aluno → `403` sem upgrade (RF-5833); IP (função injetável) e UA no `Client`.
- [x] `exec` roda o comando na `run` e devolve `false` com o hub encerrado (RNF-5803).
- [x] Kick → `4003`, fora de `clients`, `participant-left` para os demais; professor não pode ser alvo (RF-5820).
- [x] Ban por matrícula/IP remove conectados atingidos; registro de banido → `4003` sem entrar (RF-5821, RF-5822).
- [x] Mute por matrícula com prazo, sobrevive à reconexão, `chat-muted` no registro, `CHAT_MUTED` (RF-5823).
- [x] Delete: histórico com `deleted`, conteúdo vazio, sem fixação, `chat-message-deleted` (RF-5824).
- [x] Lock/pause/notice: estado, eventos a todos e no registro; `CHAT_PAUSED` só para aluno; sanitização do aviso
  (RF-5825, RF-5826, RF-5827).
- [x] `Snapshot` com participantes (IP, UA, conectado em, silêncio), mensagens públicas, bans e flags (RF-5814).
- [x] `release()` limpa o estado de moderação (RN-5803); callbacks de auditoria em connect/disconnect/refused.
- [x] `go test -race ./internal/signaling/...` verde (ou registro da impossibilidade). Sem cgo neste ambiente: `-race` indisponível; `go test ./...` e o smoke verdes.

### T5806 — Join: 403 de ban e de tranca, auditoria, lista de salas
[x] T5806
Depends On: T5805
Allowed Paths: `apps/backend/internal/room/handler.go`, `apps/backend/internal/room/store.go`,
`apps/backend/internal/room/model.go`, `apps/backend/internal/room/room_test.go`
Prohibited Paths: `apps/backend/internal/room/files.go`, `mdns*.go`, `network.go`, `origin.go`,
`apps/backend/internal/{ops,auth,signaling,webrtc}/**`, `apps/backend/cmd/**`, `apps/web/**`, `apps/desktop/**`,
`packages/**`
Checks:
- [x] `SetModerationChecker`: banido → `403` remoção; trancada → `403` entrada fechada; ordem do contrato (RF-5822,
  RF-5825).
- [x] `SetJoinAudit` chamado só no `join` aceito, com IP e UA; `SetClientIP` para o IP.
- [x] `ListActiveRooms` devolve cópias das salas não encerradas.

### T5807 — SFU: métricas por aluno e fechamento do subscriber
[x] T5807
Depends On: T5801
Allowed Paths: `apps/backend/internal/webrtc/room.go`, `apps/backend/internal/webrtc/sfu.go`,
`apps/backend/internal/webrtc/stats.go`, `apps/backend/internal/webrtc/*_test.go`
Prohibited Paths: `apps/backend/internal/{ops,auth,room,signaling,chat}/**`, `apps/backend/cmd/**`, `apps/web/**`,
`apps/desktop/**`, `packages/**`
Checks:
- [x] Receiver Report do vídeo grava perda e jitter por subscriber no laço existente, sem alterar o tratamento de PLI/FIR.
- [x] `SubscriberStats`: estado, RTT do par nomeado, bitrate por delta (mín. 1 s); sala inexistente → mapa vazio
  (RF-5815).
- [x] `CloseSubscriber` fecha e remove a `PeerConnection` (RF-5820).
- [x] `go test ./internal/webrtc/...` verde; teste de carga existente sem regressão nos perfis de 30 e 60 FPS (40/40 assinantes,
  30,0 e 60,0 FPS recebidos, 4,05 Mbps, perda 0%).

### T5808 — Entrada do painel: token, cadastro, login, PIN e fallback
[x] T5808
Depends On: T5803, T5806
Allowed Paths: `apps/backend/internal/ops/handler.go`, `apps/backend/internal/ops/session.go`,
`apps/backend/internal/ops/handler_test.go`, `apps/backend/internal/ops/security_test.go`,
`apps/backend/cmd/server/main.go`, `apps/backend/cmd/server/main_test.go`
Prohibited Paths: `apps/backend/internal/{auth,room,signaling,webrtc,chat}/**`, `apps/backend/cmd/server/lifecycle*.go`,
`apps/web/**`, `apps/desktop/**`, `packages/**`
Checks:
- [x] `POST /auth/ops-token` só com chave de host + loopback + sem XFF + `MLAB_OPS_FILE` (RF-5802).
- [x] Páginas e `api/setup` sob `/<token>/` com as condições do contrato; validação por campo; token consumido
  (RF-5803, RF-5804).
- [x] Login → pré-PIN; PIN → JWT `admin` com `sid`; 3º PIN invalida; 5 falhas por IP → `429` (RF-5806 a RF-5808).
- [x] Login e PIN funcionam com uma sessão ainda válida e devolvem um JWT novo (renovação, RF-5834).
- [x] Recadastro invalida JWT antigo (`sid`) e o caminho antigo vira fallback.
- [x] Fallback byte a byte (status, headers, corpo) para GET/POST em: caminho errado, token inválido/vencido/usado,
  sessão ausente/inválida/de professor/de aluno, chave de host inválida, sem `MLAB_OPS_FILE` (RF-5809, RF-5810).
- [x] JWT `admin` recusado em `POST /rooms`, `/link`, `/close`, upload/listagem de arquivos (RF-5833).
- [x] Nada de credencial, token, pré-PIN ou JWT no log buffer depois do fluxo completo (RNF-5802).
- [x] `main.go`: `MultiWriter` com o log buffer; `Wrap` sobre o handler de `/` (SPA e Vite).
- [x] Busca no repositório: nenhum caminho fixo de cadastro ou de painel; nomes `ops` (RF-5812).
- [x] Autorização só no servidor; papel `admin` sem acesso ao professor e ao aluno; cadastro só via chave de host +
  loopback (RNF-5801, RN-5801, RN-5802).

### T5809 — API do painel: visão, moderação, log, auditoria e exportação
[x] T5809
Depends On: T5807, T5808
Allowed Paths: `apps/backend/internal/ops/service.go`, `apps/backend/internal/ops/export.go`,
`apps/backend/internal/ops/handler.go`, `apps/backend/internal/ops/*_test.go`, `apps/backend/cmd/server/main.go`,
`apps/backend/cmd/server/smoke_test.go`, `apps/backend/cmd/server/smoke_helpers_test.go`, `scripts/smoke-report.js`
Prohibited Paths: `apps/backend/internal/{auth,room,signaling,webrtc,chat}/**`, `apps/backend/cmd/server/lifecycle*.go`,
`apps/web/**`, `apps/desktop/**`, `packages/**`
Checks:
- [x] Rotas do contrato `ops-api.md` com os status de erro (400/404) e `204` nas ações; lista de salas (RF-5813).
- [x] `main.go` liga `SetModerationChecker`, `SetJoinAudit`, `SetClientIP`, IP/UA do `serveWS`, métricas e moderação.
- [x] IP e UA só em memória, no painel e nas exportações; somem com a sala (RNF-5806).
- [x] Ações gravam auditoria e log `[ops]` sem credencial (RF-5828).
- [x] Exportação CSV (BOM, `;`) e JSON para presença, chat e auditoria (RF-5818).
- [x] Sala fechada some da lista; auditoria descartada (`Drop` no `SetRoomClosedListener`).
- [x] Smoke A21: cadastro → login → PIN → listar sala → silenciar → apagar mensagem → remover e banir → `join` 403 →
  WS com token antigo recebe `4003`.

### T5810 — Tipos compartilhados
[x] T5810
Depends On: T5801
Allowed Paths: `packages/types/src/index.ts`
Prohibited Paths: `apps/**`, `packages/ui/**`, `package.json`
Checks:
- [x] `WsMessageType` com `chat-message-deleted`, `chat-muted`, `chat-paused`, `moderator-notice`; payloads tipados;
  `deleted?` em `ChatMessagePayload`; constante do close `4003`.
- [x] `npm run lint` dos apps verde.

### T5811 — Web do aluno: remoção, mensagem apagada, silêncio, pausa e aviso
[x] T5811
Depends On: T5810
Allowed Paths: `apps/web/src/hooks/useWebRTCSubscriber.ts`, `apps/web/src/hooks/useWebRTCSubscriber.test.ts`,
`apps/web/src/pages/Room.tsx`, `apps/web/src/pages/Room.test.tsx`
Prohibited Paths: `apps/web/src/pages/Join.tsx`, `apps/web/src/App.tsx`, `apps/web/src/services/**`,
`apps/web/src/ops/**`, `apps/backend/**`, `apps/desktop/**`, `packages/**`, `package.json`
Checks:
- [x] Close `4003` → `removed`, sem reconexão; `onLeave` com o texto (RF-5829).
- [x] Mensagem apagada (evento e histórico) com o texto e sem fixação (RF-5830).
- [x] Silêncio e pausa desabilitam o campo com os textos; erros viram aviso (RF-5831).
- [x] Aviso fixado com o rótulo; vazio remove (RF-5832).

### T5812 — App do professor: mensagem apagada, pausa e aviso
[x] T5812
Depends On: T5810
Allowed Paths: `apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`, `apps/desktop/src/renderer/pages/Room.tsx` e
seus testes
Prohibited Paths: `apps/desktop/src/main/**`, demais arquivos de `apps/desktop/src/renderer/**`, `apps/backend/**`,
`apps/web/**`, `packages/**`, `package.json`
Checks:
- [x] Mensagem apagada com o texto; aviso fixado; "O chat dos alunos está pausado" sem bloquear o campo (RF-5830,
  RF-5832).
- [x] Nenhuma menção ao painel na saída de aluno removido (RN-5804).

### T5813 — App do professor: atalho, janela de cadastro e empacotamento
[x] T5813
Depends On: T5808
Allowed Paths: `apps/desktop/src/main/opsShortcut.ts`, `apps/desktop/src/main/opsShortcut.test.ts`,
`apps/desktop/src/main/main.ts`, `apps/desktop/src/main/backendManager.ts`,
`apps/desktop/src/main/backendManager.test.ts`, `apps/desktop/package.json` (só `extraResources`)
Prohibited Paths: `apps/desktop/src/main/preload.ts`, `hostKey.ts`, `annotationOverlayWindow.ts`,
`apps/desktop/src/renderer/**`, `apps/backend/**`, `apps/web/**`, `packages/**`
Checks:
- [x] `isOpsShortcut` só para `Ctrl+Shift+Alt+F12` em `keyDown` (RF-5805, C-5813).
- [x] Janela sem preload, `sandbox`, `contextIsolation`, sem `nodeIntegration`, navegação e `window.open` restritos.
- [x] Chave de host e token nunca em log (teste como o dos segredos do `backendManager`).
- [x] `buildBackendEnv` com `MLAB_OPS_FILE` e `OPS_WEB_DIR`; `extraResources` com `web-ops`.

### T5814 — Bundle do painel e telas de cadastro e entrada
[x] T5814
Depends On: T5808
Allowed Paths: `apps/web/ops.html`, `apps/web/vite.ops.config.ts`, `apps/web/src/ops/**`, `apps/web/package.json`
(scripts), `apps/web/tsconfig.json`, `turbo.json`, `.gitignore`
Prohibited Paths: `apps/web/index.html`, `apps/web/vite.config.ts`, `apps/web/src/{pages,hooks,services}/**`,
`apps/web/src/App.tsx`, `apps/backend/**`, `apps/desktop/**`, `packages/**`
Checks:
- [x] `npm run build -w apps/web` gera `dist` e `dist-ops`; `dist-ops` com `base` relativo.
- [x] Cadastro (validação por campo, confirmação de senha, caminho mostrado uma vez com copiar), login e PIN contra a
  API; JWT só em memória.
- [x] `bundle.test.ts`: nenhum arquivo de `dist/` contém os marcadores do painel (RF-5811).
- [x] `npm run test -w apps/web` e `npm run lint` verdes.

### T5815 — Telas do painel
[ ] T5815
Depends On: T5809, T5814, T5818, T5819
Allowed Paths: `apps/web/src/ops/**`
Prohibited Paths: tudo fora de `apps/web/src/ops/**`
Checks:
- [ ] Salas; participantes com IP, navegador, sistema, tempo, métricas; ações com confirmação (ban por IP mostra quantos
  compartilham o IP).
- [ ] Chat público com apagar; trancar, pausar, aviso; log com filtro; auditoria; exportação.
- [ ] Polling de 2 s só com a aba visível; sessão vencida volta ao login (RF-5819).
- [ ] Log com a seletora "Backend | App do professor" e filtro por texto (RF-5837).
- [ ] Botão "Baixar log" da fonte selecionada (RF-5838).
- [ ] Aba "Log dos alunos" com a linha do tempo por aluno, o motivo das saídas, filtro por aluno e exportação (RF-5841).
- [ ] Tempo restante e "Renovar sessão" no cabeçalho; alerta a 5 min (adiado para 1 min ao fechar) com nome, senha e
  PIN; JWT trocado sem perder a sala aberta, filtros nem o log; erro mantém a sessão atual (RF-5834).
- [ ] Testes de componentes das ações principais verdes.

### T5817 — Log do app do professor com os eventos da transmissão
[x] T5817
Depends On: T5812
Allowed Paths: `apps/desktop/src/main/windowLog.ts`, `apps/desktop/src/main/windowLog.test.ts`,
`apps/desktop/src/main/main.ts`, `apps/desktop/src/main/backendManager.ts`, `apps/desktop/src/main/backendManager.test.ts`,
`apps/desktop/src/renderer/hooks/useWebRTCPublisher.ts`
Prohibited Paths: `apps/desktop/src/main/preload.ts`, `hostKey.ts`, demais arquivos de `apps/desktop/src/renderer/**`,
`apps/backend/**`, `apps/web/**`, `packages/**`, `package.json`
Checks:
- [x] `formatWindowLog` grava aviso/erro e linhas `[WebRTC Publisher]`/`[Capture]` com o prefixo `[Janela]`, ignora o
  resto e mascara `token=` e a chave de host (RF-5835).
- [x] O hook de publicação registra as mudanças de estado da conexão WebRTC e do WebSocket (RF-5835).
- [x] `buildBackendEnv` passa `MLAB_APP_LOG_FILE` (RF-5836).
- [x] `npm run test -w apps/desktop` e `npm run lint` verdes.

### T5818 — Log do app do professor na API do painel
[x] T5818
Depends On: T5809
Allowed Paths: `apps/backend/internal/ops/applog.go`, `apps/backend/internal/ops/applog_test.go`,
`apps/backend/internal/ops/service.go`, `apps/backend/internal/ops/service_test.go`, `apps/backend/cmd/server/main.go`
Prohibited Paths: `apps/backend/internal/{auth,room,signaling,webrtc,chat}/**`, `apps/web/**`, `apps/desktop/**`,
`packages/**`
Checks:
- [x] Lê no máximo 1 MiB do fim do arquivo e devolve as últimas 2.000 linhas numeradas pela posição em bytes (RF-5836).
- [x] `source=app` sem arquivo → lista vazia; `source` inválido → `400`; `source=backend` igual ao RF-5816.
- [x] `main.go` passa o caminho de `MLAB_APP_LOG_FILE` ao serviço.
- [x] `GET /api/logs/export?source=backend|app` baixa o log em `.txt` com o nome do contrato; `source` inválido →
  `400` (RF-5838).

### T5819 — Log dos alunos: motivo da saída, recusas e exportação
[x] T5819
Depends On: T5818
Allowed Paths: `apps/backend/internal/signaling/client.go`, `apps/backend/internal/signaling/hub.go`,
`apps/backend/internal/signaling/moderation.go`, `apps/backend/internal/signaling/*_test.go`,
`apps/backend/internal/room/handler.go`, `apps/backend/internal/room/room_test.go`,
`apps/backend/internal/ops/export.go`, `apps/backend/internal/ops/service_test.go`,
`apps/backend/cmd/server/main.go`, `apps/backend/cmd/server/smoke_test.go`
Prohibited Paths: `apps/backend/internal/{auth,webrtc,chat}/**`, `apps/web/**`, `apps/desktop/**`, `packages/**`
Checks:
- [x] Saída com o motivo: navegador fechou (com o código), sem resposta do ping, erro de rede, 4001, 4003, sala
  encerrada (RF-5839).
- [x] Recusas do `join` auditadas com o motivo: banido, trancada, matrícula em uso, sala cheia (RF-5840).
- [x] `export?kind=students` em CSV e JSON, ordenado por aluno e hora (RF-5841).
- [x] `go test ./...` e o smoke verdes.

### T5816 — Converge, validação manual e versão
[ ] T5816
Depends On: T5811, T5812, T5813, T5815, T5817, T5818, T5819
Allowed Paths: `spec-kit/specs/058-painel-de-diagnostico/**`, `package.json`, `package-lock.json`,
`apps/*/package.json`, `packages/*/package.json`
Prohibited Paths: `apps/**/src/**`, `apps/backend/internal/**`, `apps/backend/cmd/**`, `packages/**/src/**`, `.github/**`
Checks:
- [ ] `converge.md` com evidências, desvios e impacto de versão (MINOR, C-5814).
- [ ] Validação manual (spec §11) registrada: professor, dois alunos de navegadores diferentes, outro PC na LAN.
- [ ] Teste de carga da SFU nos perfis de 30 e 60 FPS (`MLAB_LOADTEST_FPS=30` e `=60`), com o resultado no `converge.md`.
- [ ] `npm run bump -- minor` e `npm run version:check`; commit `chore(release): versao X.Y.Z`.
- [ ] `npm run spec:check -- spec-kit/specs/058-painel-de-diagnostico` com PASS.
