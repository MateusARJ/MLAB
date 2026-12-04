# Checklist de Requisitos: Painel de Diagnóstico

Feature: `058-painel-de-diagnostico`
Status: APPROVED

## Completude

- [x] Cada requisito (RF-5801 a RF-5841, RNF-5801 a RNF-5807, RN-5801 a RN-5804) tem task (ver `analyze.md` §2).
- [x] Ambiguidades fechadas (C-5801 a C-5818), incluindo as decisões técnicas sobre FPS, mensagens privadas, renovação da sessão, remover ×
  banir, polling e atalho.
- [x] Evidência registrada: leitura de `signaling/{hub,client,handler}.go`, `room/{handler,store,model}.go`,
  `auth/{jwt,model}.go`, `webrtc/{room,sfu}.go`, `cmd/server/main.go`, `apps/desktop/src/main/{main,backendManager}.ts`,
  `apps/web/src/hooks/useWebRTCSubscriber.ts` e `apps/desktop/package.json` na `main` @ `4c55dcc`.
- [x] Estados e erros tabelados (spec §8); edge cases (spec §9): IP compartilhado, ngrok, reinício, arquivo corrompido,
  recadastro, remoção sem ban, mensagem fixada apagada, alvo inválido, dois painéis.

## Coerência

- [x] ADR 0013 aprovada; exceções às ADRs 0005 e 0006 limitadas ao papel `admin` e ao arquivo de hashes.
- [x] Textos do aluno e do professor iguais aos aprovados (C-5805).
- [x] Contratos novos e mudanças na 001 são adições (RNF-5805); nenhum fluxo do professor muda.
- [x] Nenhum caminho fixo de cadastro ou painel no código (RF-5812); `POST /auth/ops-token` responde como fallback sem a
  chave de host.
- [x] Papéis: `admin` não vale em rotas do professor nem no WebSocket (RF-5833).
- [x] Dependência nova só a promoção de `golang.org/x/crypto` (ADR 0013 §7); versão MINOR.
- [x] IDs `58xx` não colidem (busca por `RF-58`, `C-58`, `T58` em `spec-kit/` e `docs/` só acha esta feature).

## Viabilidade

- [x] O hub já é testado chamando `onRegister`/`route` direto; comandos por canal seguem o padrão de `internal`.
- [x] O smoke sobe o servidor real (`smoke_helpers_test.go`), o que cobre o fluxo A20.
- [x] `pion/webrtc` v3.3 expõe `GetStats` (par ICE, transporte) e o RTCP do aluno já é lido em `room.go`.
- [x] O app desktop já monta janelas no main e o ambiente do backend por `buildBackendEnv`.

## Resultado

APPROVED
