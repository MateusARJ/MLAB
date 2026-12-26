package signaling

import "sort"

// Histórico do chat privado (066). Fica separado de chatHistory para o painel de diagnóstico, que lê e apaga só as
// públicas, nunca alcançar uma mensagem privada (RN-6602). Tudo aqui é exclusivo da goroutine run().

// maxPrivateHistory é o limite de mensagens guardadas por conversa (066/RF-6601).
const maxPrivateHistory = 200

// privateEntry guarda a ordem de envio na sala: sent_at só tem precisão de segundos.
type privateEntry struct {
	seq uint64
	msg ChatRecvPayload
}

// conversationOf devolve o participant_id do aluno dono da conversa, ou "" quando não há conversa a guardar
// (066/RF-6602, RF-6603). A matrícula não serve de chave: quem entrasse com ela depois leria a conversa (RN-6601).
func (h *Hub) conversationOf(sender *Client, targetID string) string {
	if sender.role == RoleAluno {
		return sender.participantID
	}
	if target, ok := h.clients[targetID]; ok && target.role == RoleAluno {
		return targetID
	}
	if _, ok := h.privateHistory[targetID]; ok {
		return targetID
	}
	return ""
}

// storePrivate guarda a mensagem na conversa. A que sai pelo limite libera a vaga de fixação (066/RF-6605).
func (h *Hub) storePrivate(conversation string, msg ChatRecvPayload) {
	if conversation == "" {
		return
	}
	if h.privateHistory == nil {
		h.privateHistory = make(map[string][]privateEntry)
	}
	h.privateSeq++
	entries := append(h.privateHistory[conversation], privateEntry{seq: h.privateSeq, msg: msg})
	if excess := len(entries) - maxPrivateHistory; excess > 0 {
		for _, old := range entries[:excess] {
			delete(h.pinnedPrivate[conversation], old.msg.MessageID)
		}
		entries = append([]privateEntry(nil), entries[excess:]...)
	}
	h.privateHistory[conversation] = entries
}

// pinPrivate reflete a fixação na cópia guardada (066/RF-6605).
func (h *Hub) pinPrivate(conversation, messageID string, pinned bool) {
	entries := h.privateHistory[conversation]
	for i := range entries {
		if entries[i].msg.MessageID == messageID {
			entries[i].msg.Pinned = pinned
			return
		}
	}
}

// sendPrivateHistory envia ao recém-registrado as conversas a que ele tem direito: o aluno, só a própria; o professor,
// todas, em ordem de envio. Vai mesmo vazio, para o cliente reconhecer o primeiro carregamento (066/RF-6604).
func (h *Hub) sendPrivateHistory(c *Client) {
	var entries []privateEntry
	switch c.role {
	case RoleAluno:
		entries = h.privateHistory[c.participantID]
	case RoleProfessor:
		for _, conversation := range h.privateHistory {
			entries = append(entries, conversation...)
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].seq < entries[j].seq })
	default:
		return
	}
	messages := make([]ChatRecvPayload, 0, len(entries))
	for _, e := range entries {
		messages = append(messages, e.msg)
	}
	c.sendJSON(TypePrivateChatHistory, ChatHistoryPayload{Messages: messages})
}
