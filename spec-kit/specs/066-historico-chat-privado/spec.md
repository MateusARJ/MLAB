# Spec: Histórico do Chat Privado e Contador de Não Lidas

Status: READY
Feature ID: `066-historico-chat-privado`
Origem: issue #184. Emenda a US-13, a US-15 e a RN-304 da `003-classroom-interaction` (privadas passam a ter histórico
próprio) e a ADR 0016 §8 (dono da conversa).

## 1. Objetivo

Manter a conversa privada entre aluno e professor quando a página é atualizada ou a conexão cai, e fazer o contador da
aba privada mostrar só mensagens recebidas e ainda não lidas.

## 2. Contexto

Verificado em 2026-12-26 na `main` @ `898e778`:

- `signaling/hub.go` (`onChatMessage`): o ramo privado só repassa a mensagem; só o público vai para `chatHistory`.
- `signaling/hub.go` (`onRegister`): só o histórico público é enviado.
- `useWebRTCSubscriber.ts` e `useWebRTCPublisher.ts`: `chat-history` substitui a lista inteira, inclusive as privadas
  que o cliente já tinha.
- Uma mensagem privada enviada enquanto o destinatário está reconectando se perde.
- `apps/web/src/pages/Room.tsx` e `apps/desktop/src/renderer/pages/Room.tsx`: o badge é o total de privadas, inclusive as
  próprias, e nunca zera.
- O aluno guarda a sessão em `sessionStorage` (`apps/web/src/App.tsx`): ao atualizar a página ele volta com o mesmo token
  e o mesmo `participant_id`. O ID só muda num novo `join`. A issue supunha que mudava a cada reconexão.
- No app do professor a sala vive no estado do React (`App.tsx`): recarregar a janela volta para a identificação, e criar
  outra sala apaga a anterior (`room/handler.go`, `createRoom`).

## 3. Escopo

### Incluído

- Histórico privado em memória no hub, por conversa, e entrega a quem tem direito.
- Fixação privada preservada no histórico.
- Contador de não lidas da aba privada no web e no desktop.

### Não incluído

- Restaurar a sala depois de recarregar a janela do app do professor (C-6603).
- Recuperar a conversa num novo `join`, com ou sem matrícula (C-6601).
- Acesso do painel de diagnóstico às mensagens privadas.
- Desligar o chat público (#181).
- Contador por aluno no seletor de conversa.

## 4. Atores

- **Aluno:** conversa em particular com o professor.
- **Professor:** conversa em particular com cada aluno.

## 5. User Stories

### US-6601 — Conversa mantida

Como aluno, quero atualizar a página sem perder a conversa com o professor.

- Dado uma conversa em andamento, quando atualizo a página, então a aba "Professor" mostra as mensagens anteriores.

### US-6602 — Mensagens durante a queda

Como professor, quero receber as mensagens privadas enviadas enquanto minha conexão estava caída.

- Dado que reconectei à mesma sala, então vejo todas as conversas, com o que chegou durante a queda.

### US-6603 — Contador útil

Como aluno ou professor, quero ver no contador só o que recebi e ainda não li.

## 6. Requisitos Funcionais

- RF-6601: o hub guarda em memória as mensagens privadas por conversa, no máximo as 200 mais recentes de cada uma, já
  sanitizadas e mascaradas como na entrega.
- RF-6602: a conversa é identificada pelo `participant_id` do aluno, com ou sem matrícula.
- RF-6603: a mensagem do professor é guardada se o `target_id` é de um aluno conectado ou de uma conversa existente. Sem
  `target_id`, ou com um desconhecido, ela não é guardada e o comportamento de hoje não muda.
- RF-6604: a cada registro aceito, o servidor envia `private-chat-history` com `{ messages }`, mesmo vazio: ao aluno, só a
  própria conversa; ao professor, todas, em ordem de envio.
- RF-6605: fixar ou desafixar uma mensagem privada atualiza a cópia guardada, e o histórico a entrega com `pinned`. Uma
  mensagem fixada que sai do histórico pelo limite libera a vaga de fixação.
- RF-6606: no web e no desktop, `chat-history` substitui só as mensagens públicas; `private-chat-history` é unido às
  privadas já exibidas, sem duplicar `message_id`.
- RF-6607: o contador da aba privada conta só mensagens recebidas (no aluno, as do professor; no professor, as dos
  alunos) e não lidas.
- RF-6608: o contador zera quando a aba privada está visível (painel do chat aberto na aba privada) e não sobe enquanto
  ela estiver visível.
- RF-6609: as mensagens do primeiro `private-chat-history` não contam como não lidas, nem no contador da aba nem no
  contador geral do chat. As recebidas durante uma queda e entregues na reconexão contam.
- RF-6610: o histórico privado é descartado quando a sala encerra.

## 7. Requisitos Não Funcionais

- RNF-6601 — segurança: a seleção do histórico é feita no servidor, pelo `participant_id` do token (AGENTS.md §8).
- RNF-6602 — estado: só em memória (ADR 0005); nada em disco nem em log.
- RNF-6603 — interface: nenhum estilo, cor, componente ou layout novo.
- RNF-6604 — dependências: nenhuma nova.

## 8. Regras de Negócio

- RN-6601: nenhum aluno recebe mensagem privada de outro, ao vivo ou no histórico, inclusive quem entra depois com a mesma
  matrícula.
- RN-6602: o painel de diagnóstico não lê, exporta nem apaga mensagens privadas.

## 9. Estados e Erros

| Situação | Resultado |
|---|---|
| Aluno atualiza a página (mesmo token) | recebe a própria conversa |
| Aluno faz novo `join`, mesma matrícula | histórico privado vazio |
| Aluno sem matrícula atualiza a página | recebe a própria conversa |
| Professor reconecta à mesma sala | recebe todas as conversas |
| Professor escreve a aluno em reconexão, com conversa existente | guardada; entregue quando ele voltar |
| Mais de 200 mensagens numa conversa | as mais antigas saem; as outras conversas não mudam |
| Sala encerrada | histórico descartado |

## 10. Dados/Contratos impactados

- `003-classroom-interaction/contracts/signaling-classroom.md`: evento `private-chat-history`.
- `packages/types/src/index.ts`: tipo do evento e payload.

## 11. Critérios de Sucesso

- Testes Go cobrem a §9 e o isolamento (RN-6601, RN-6602); Vitest cobre a união dos históricos e os contadores nos dois
  apps.

## 12. Perguntas que bloqueiam a implementação

- [x] Nenhuma. Respondidas em `clarify.md` (C-6601 a C-6605).
