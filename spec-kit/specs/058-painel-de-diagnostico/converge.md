# Converge: Painel de Diagnóstico

Feature: `058-painel-de-diagnostico`
Mode: READ-ONLY sobre o código (só este arquivo e o `tasks.md` são escritos)
Data: 2026-12-04
Commits avaliados: `840bb43` (ADR 0013) a `e52a93a` (T5815), na branch `feat/painel-moderacao-oculto`
Status: CONVERGED (2026-12-11, depois da validação manual)

## Entradas

- `spec.md` (RF-5801 a RF-5841), `clarify.md` (C-5801 a C-5818), `plan.md`, `tasks.md` (T5801 a T5819), ADR 0013
- contratos: `contracts/ops-api.md`, `contracts/signaling-moderation.md`, `001/contracts/signaling.md` (`4003`),
  `001/contracts/room-api.md` (`403`)
- suítes (todas na branch, depois da T5815):
  - `npm run test` (turbo): backend todos os pacotes verdes; web 7 arquivos / 106 testes; desktop 38 arquivos /
    426 testes; `npm run lint`: 5 de 5;
  - `go test -count=1 -tags smoke -run TestSmoke ./cmd/server/`: verde, incluindo o A21 (fluxo do painel);
  - `gofmt -l` vazio nos arquivos Go alterados (conferido sem o CRLF da cópia de trabalho);
  - `npx playwright test` (e2e do aluno, desktop e mobile): 14 de 14 na maior parte das rodadas; falhas
    intermitentes em A3, A10 e A15 também na `main` (ver §7, issue #187);
  - teste de carga da SFU (`go test -tags loadtest`), 40 assinantes:

| Perfil | Conectados | FPS recebido | Bitrate por aluno | Perda pós-NACK | Encaminhamento p95 | Entrada p95 | CPU |
|---|---|---|---|---|---|---|---|
| 30 FPS | 40/40 | 30,0 | 4,05 Mbps | 0% | 17,35 ms | 4.098 ms | 1,12 núcleo |
| 60 FPS | 40/40 | 60,0 | 4,05 Mbps | 0% | 7,58 ms | 2.918 ms | 0,96 núcleo |

## 1. Requisitos atendidos

| Requisito | Evidência |
|---|---|
| RF-5801 | `ops/credentials.go`; `credentials_test.go` (sem texto claro, `0600`, arquivo inválido, recadastro) |
| RF-5802, RF-5803 | `ops/handler.go`, `ops/setup_token.go`; `TestOps_RespostasIguaisAoFallback`, `TestNewServer_PainelDeDiagnostico` |
| RF-5804 | `TestOps_CadastroValidaCampos`, `TestOps_RecadastroDerrubaSessoes`; `ops/Setup.tsx` + `ops.test.tsx` |
| RF-5805 | `desktop/src/main/opsShortcut.ts`, `main.ts`; `opsShortcut.test.ts` |
| RF-5806 a RF-5808 | `TestOps_FluxoCompleto`, `TestOps_PINEBloqueio`; `Credentials.tsx` + `ops.test.tsx` (3º PIN volta ao início) |
| RF-5809, RF-5810 | `TestOps_RespostasIguaisAoFallback` (status, headers e corpo comparados byte a byte) |
| RF-5811 | `vite.ops.config.ts` (`dist-ops`), `ops/bundle.test.ts` (sem import do painel no aluno; `dist/` sem marcas) |
| RF-5812 | nomes `ops`/"diagnóstico"; nenhum caminho fixo de painel ou cadastro (`/auth/ops-token` só responde com a chave de host) |
| RF-5813 a RF-5816 | `ops/service.go`; `TestService_ListaEDetalhe`, `TestService_Logs`; `RoomView.tsx`, `LogPanel.tsx` |
| RF-5817, RF-5828 | `ops/audit.go`, `service.go` (`record`); `TestService_AcoesEAuditoria`; smoke A21 |
| RF-5818 | `ops/export.go`; `TestService_Exportacao` (BOM, `;`, fórmulas neutralizadas) |
| RF-5819 | `usePolling.ts` (2 s, só com a aba visível) |
| RF-5820 a RF-5827 | `signaling/moderation.go`; `hub_moderation_test.go`; `room_test.go` (`TestJoinModeracao`); smoke A21 |
| RF-5829 a RF-5832 | web: `useWebRTCSubscriber.ts`, `Room.tsx` e testes; desktop: `useWebRTCPublisher.ts`, `Room.tsx`, `RoomModeration.test.tsx` |
| RF-5833 | `TestServeWS_RecusaPapelAdmin`; `TestNewServer_PainelDeDiagnostico` (403 nas rotas do professor) |
| RF-5834 | `SessionBar.tsx`; `ops.test.tsx` (alerta a 5 min, adiamento para 1 min, renovação sem perder a tela); `TestOps_FluxoCompleto` (login/PIN com sessão ativa) |
| RF-5835 | `desktop/src/main/windowLog.ts`, `useWebRTCPublisher.ts`; `windowLog.test.ts` (filtro, máscara de token e chave) |
| RF-5836 a RF-5838 | `ops/applog.go`, `service.go`; `applog_test.go`; `LogPanel.tsx` + `ops.test.tsx` |
| RF-5839 a RF-5841 | `signaling/client.go` (`classifyReadError`), `hub.go`, `moderation.go`, `room/handler.go`, `ops/export.go`; `TestClassifyReadError`, `TestModeracao_MotivoDasSaidas`, `TestJoinModeracao`, `TestService_LogDosAlunos`; smoke A21 |
| RNF-5801, RN-5801, RN-5802 | autorização no servidor (`ops/handler.go`, `authorized`: papel `admin` e `sid` da credencial atual); cadastro só com chave de host + loopback |
| RNF-5802 | `TestOps_LogSemSegredos`; `windowLog.test.ts`; `backendManager.test.ts` |
| RNF-5803 | ações no hub por `exec` na goroutine `run`; ban e tranca sob `moderationMu` (`-race` indisponível neste ambiente: sem cgo) |
| RNF-5804 | `BenchmarkVerifySecret`: cerca de 99 ms por verificação |
| RNF-5805 | contratos só com adições (`4003`, `403`, eventos novos, campo `deleted`, rotas do painel) |
| RNF-5806 | IP e user-agent só em memória (hub, auditoria), descartados com a sala (`release`, `Audit.Drop`) |
| RNF-5807 | só `golang.org/x/crypto` promovida a direta; nada novo no npm |
| RN-5803, RN-5804 | `TestModeracao_SalaEncerradaLimpaEstado`; `TestModeracao_KickFecha4003EAvisaSaidaComum` (o professor só recebe `participant-left`/`participants-update`) |

## 2. Requisitos parcialmente atendidos

Nenhum. A validação manual (spec §11) foi declarada concluída pelo responsável em 2026-12-11. Os logs do app instalado
2.4.0 (`mlab-main.log`, `mlab-backend.log`) mostram o cadastro, a sessão do painel, o aviso e a tranca, sem token,
chave de host, senha, PIN nem o caminho do painel.

Conferência antes do PR (2026-12-11, Node 26.15.0, sem Go instalado nesta máquina):

- `npx turbo run build lint test` sem o backend: build e lint verdes. O web passa 106 de 106 com
  `NODE_OPTIONS=--no-experimental-webstorage`; sem a flag, 7 testes do `Room.test.tsx` (049) falham pelo
  `localStorage` nativo do Node 26 (desvio #188, que não vem da 058);
- `go vet`/`go test` do backend ficam para o CI do PR (Node 20 + Go), porque a última execução local já está nas
  Entradas;
- `npm run spec:check` PASS e `npm run version:check` 2.4.0.

## 3. Divergências (código ≠ spec/plan/contrato)

Nenhuma.

## 4. Código sem requisito (implementado fora de spec/task)

| Comportamento | Onde | Encaminhamento |
|---|---|---|
| Nenhum comportamento novo. Observação: no modo de desenvolvimento (`npm run dev`) o Vite também serve `ops.html`; a tela não dá acesso sem o caminho secreto e a credencial, e o instalador não inclui esse servidor | `apps/web/ops.html` | registrado; sem ação |

## 5. Testes faltantes

- Nenhum automatizado. A auditoria de uma sala que fecha sem nunca ter tido WebSocket (só `join`) não é descartada no
  fechamento (o descarte vem do hub); o volume é limitado a 2.000 eventos por sala e some quando o backend reinicia.

## 6. Novas tasks necessárias

- Nenhuma nesta feature. A instabilidade do e2e segue na issue #187.

## 7. Desvios registrados

| Issue | Labels | Bloqueante? | Situação |
|---|---|---|---|
| #187 | bug, desvio, area:backend, area:web | não | aberta: e2e A3/A10/A15 com o vídeo do professor que às vezes não chega ao aluno, com a mesma frequência na `main` (rodadas alternadas: 2 de 6 na `main`, 2 de 6 na branch). Em 2026-12-11 foi comentada com a forma 2 vista no app instalado 2.4.0 |
| #188 | bug, desvio, area:web | não | aberta: com Node 26, o `localStorage` nativo encobre o do jsdom e 7 testes do `Room.test.tsx` (049) falham; o CI usa Node 20 |

## 8. Impacto de versão

| Nível | Versão resultante | Justificativa |
|---|---|---|
| MINOR | 2.4.0 | funcionalidade nova (painel, moderação, logs) e adições compatíveis em contrato, sem remover campo, rota ou evento (`docs/versionamento.md` §2; C-5814) |

## 9. Resultado

- [ ] OPEN
- [x] CONVERGED — validação manual declarada pelo responsável em 2026-12-11; não há divergência nem código sem
  requisito.
