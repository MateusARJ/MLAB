# Converge: Histórico do Chat Privado e Contador de Não Lidas

Feature: `066-historico-chat-privado`
Status: DONE
Branch: `feat/historico-chat-privado`, a partir da `main` @ `898e778` (2.8.0)

## 1. Evidências

Ambiente local: Windows 11.

- `go vet ./...` e `go test -count=1 ./...` verdes, com 7 testes novos em `hub_private_history_test.go`.
- Vitest: web 130/130 (9 arquivos); desktop 556/556 (48 arquivos). `npm run lint` e `npm run spec:check` verdes.
- E2E com backend real e professor simulado, no Edge (o Chromium do Playwright não está instalado nesta máquina): os 17
  cenários existentes passaram; `A14` e o `A15` do projeto mobile só na segunda tentativa, porque o navegador fechou
  (`TargetClosedError`), e os dois passaram sem nova tentativa ao repetir.
- Cenário temporário da feature (não versionado: `e2e/` está fora do Scope Lock), verde no desktop e no mobile, com um
  professor e dois alunos: contador sobe e zera, a conversa volta depois do F5, o professor reconectado recebe as duas
  mensagens e nenhuma mensagem do WebSocket do segundo aluno contém a conversa do primeiro.
- Pior caso medido: 50 conversas de 200 mensagens curtas geram um `private-chat-history` de 2,8 MB para o professor.

## 2. Requisitos

| Requisito | Evidência |
|---|---|
| RF-6601, RF-6605 | `TestHistoricoPrivado_FixacaoELimitePorConversa` |
| RF-6602, RF-6604, RN-6601 | `TestHistoricoPrivado_CadaUmRecebeOQueEhSeu`, `..._MesmaMatriculaEmNovoJoinNaoRecebe`; cenário E2E |
| RF-6603 | `TestHistoricoPrivado_AlvoDesconhecidoNaoEhGuardado`, `..._MensagensDuranteAQueda` |
| RF-6606, RF-6609 | `chatHistory.test.ts` e testes dos hooks nos dois apps |
| RF-6607, RF-6608 | `Room.test.tsx` nos dois apps; cenário E2E no web |
| RF-6610, RN-6602 | `TestHistoricoPrivado_PainelNaoAlcancaEEncerramentoDescarta` |
| RNF-6601, RNF-6602 | seleção em `sendPrivateHistory`, pelo `participant_id` do token; só em memória, sem log do conteúdo |
| RNF-6603, RNF-6604 | nenhum estilo, componente ou dependência novos |

## 3. Desvios registrados

- Nenhum.

## 4. Trabalho restante

- Não executado: teste manual com o app Electron e um celular físicos (o professor foi simulado e o celular, emulado) e
  `go test -race` (exige cgo, sem compilador C nesta máquina).
- Fora do escopo (C-6603): recarregar a janela do app do professor continua perdendo a sala.
- Mensagem privada enviada antes de o professor começar a transmitir chega no primeiro histórico e, pela RF-6609, não
  aparece no contador.

## 5. Impacto de versão

**MINOR** (C-6605), 2.8.0 → 2.9.0: capacidade nova e adição compatível em contrato (`private-chat-history`)
(`docs/versionamento.md` §2).
