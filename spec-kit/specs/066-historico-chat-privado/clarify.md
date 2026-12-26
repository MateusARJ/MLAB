# Clarify: Histórico do Chat Privado e Contador de Não Lidas

Feature: `066-historico-chat-privado`
Status: CLOSED

C-6601 foi decidida pelo responsável (MateusARJ) em 2026-12-26, ao aprovar o plano com as opções recomendadas. As demais
são consequências técnicas registradas aqui para a revisão dos artefatos, antes do código.

## C-6601 — Dono da conversa

- **Opções:** (A) participante (`participant_id` do token); (B) matrícula normalizada, como propunha a issue #184.
- **Resposta aprovada:** **A**. O `participant_id` já sobrevive à atualização da página. Como não há login, a matrícula
  deixaria qualquer pessoa ler a conversa ao entrar com ela depois da saída do aluno.
- **Custo aceito:** um novo `join` (aba fechada, sair e entrar) começa com a conversa vazia para o aluno; o professor
  continua vendo a anterior.
- **Impacto:** RF-6602, RN-6601; nota na ADR 0016 §8.

## C-6602 — Formato da entrega

- **Resposta:** evento novo `private-chat-history`, enviado mesmo vazio. O `chat-history` não muda, então o contrato é
  compatível. O envio vazio permite ao cliente distinguir o primeiro carregamento da reconexão (RF-6609).

## C-6603 — "Professor recarrega o app"

- **Contexto:** o critério da issue supõe que a sala continua depois da recarga. Hoje a recarga da janela perde a sala,
  com ou sem histórico.
- **Resposta:** esta feature cobre a reconexão do professor à mesma sala. Restaurar a sala depois da recarga exige
  guardar a sessão no app e é outra feature.
- **Impacto:** US-6602; seção "Não incluído". O critério da issue é ajustado no PR.

## C-6604 — Mensagens recebidas durante a queda

- **Resposta:** contam como não lidas, porque a pessoa ainda não as viu. Só o primeiro carregamento não conta.

## C-6605 — Entrega, IDs e versão

- **Entrega:** um PR para a `main`, branch `feat/historico-chat-privado`. A #181 vem depois, em feature própria.
- **IDs:** `US-660x`, `RF-66xx`, `RNF-660x`, `RN-660x`, `C-660x` e `T660x`.
- **Versão:** **MINOR** (`docs/versionamento.md` §2): capacidade nova e adição compatível em contrato.

## Resultado

CLOSED: C-6601 a C-6605 respondidas, sem ambiguidade em aberto.
