#  RF009 — Chat de Texto em Tempo Real

> **Categoria:** Comunicação
> **Prioridade:** Média
> **Status:**  Aprovado

---

##  Descrição

O sistema deve suportar chat de texto em tempo real via WebSocket para todos os participantes conectados na sala.

---

##  Justificativa e Impacto

Facilitar a interação, perguntas e respostas durante a aula sem interromper a transmissão de voz do professor.

---

##  Detalhes de Implementação Técnicos

- Mensagem do tipo `chat-message` é validada pelo servidor e propagada para todos os clientes conectados ao Hub da sala.
- Pelo painel de diagnóstico (`058-painel-de-diagnostico`, ADR 0013), uma mensagem pública pode ser apagada (vira
  "Mensagem apagada pelo moderador da transmissão" para todos), um aluno pode ser silenciado e o chat dos alunos pode
  ser pausado (RF-5823, RF-5824, RF-5826).
- A conversa privada é mantida em memória para o mesmo participante, no máximo 200 mensagens por conversa, e o contador
  da aba privada mostra só as recebidas e não lidas (`066-historico-chat-privado`, RF-6601 a RF-6610).

---

##  Relação com Regras de Negócio e Outros Requisitos

- **Documento Principal:** [requirements.md](../../requirements.md)
