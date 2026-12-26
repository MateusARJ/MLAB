package signaling

import (
	"encoding/json"
	"fmt"
	"testing"
)

// Testes do histórico do chat privado (066/T6602).

func sendPrivate(hub *Hub, c *Client, target, content string) {
	hub.exec(func() {
		// O limite de mensagens por segundo não é o que se testa aqui.
		hub.chatLimits[c.participantID] = &chatTracker{}
		hub.route(&envelope{client: c, msg: WsMessage{Type: TypeChatMessage,
			Payload: mustMarshal(ChatSendPayload{Content: content, IsPrivate: true, TargetID: target})}})
	})
}

func pinPrivateMsg(hub *Hub, prof *Client, target, id string, pinned bool) {
	hub.exec(func() {
		hub.route(&envelope{client: prof, msg: WsMessage{Type: TypePinMessage,
			Payload: mustMarshal(PinMessageSendPayload{MessageID: id, Pinned: pinned, IsPrivate: true, TargetID: target})}})
	})
}

// privateHistoryOf lê o private-chat-history pendente do cliente; falha se ele não veio.
func privateHistoryOf(t *testing.T, c *Client) []ChatRecvPayload {
	t.Helper()
	msgs, _ := drain(c)
	m, ok := findMsg(msgs, TypePrivateChatHistory)
	if !ok {
		t.Fatalf("%s não recebeu private-chat-history", c.participantID)
	}
	var p ChatHistoryPayload
	if err := json.Unmarshal(m.Payload, &p); err != nil || p.Messages == nil {
		t.Fatalf("payload inválido (messages deve ser lista): %s", m.Payload)
	}
	return p.Messages
}

func contents(msgs []ChatRecvPayload) string {
	out := []string{}
	for _, m := range msgs {
		out = append(out, m.Content)
	}
	return fmt.Sprint(out)
}

func reconnect(t *testing.T, hub *Hub, pid, studentID string, role Role) *Client {
	t.Helper()
	c := modClient(hub, pid, studentID, role, "")
	join(t, hub, c)
	return c
}

func TestHistoricoPrivado_CadaUmRecebeOQueEhSeu(t *testing.T) {
	hub := newHub("sala-hist-priv", nil)
	prof := reconnect(t, hub, "prof", "", RoleProfessor)
	a1 := reconnect(t, hub, "a1", "2025116TADS0001", RoleAluno)
	guest := reconnect(t, hub, "g1", "", RoleAluno)
	if got := privateHistoryOf(t, a1); len(got) != 0 {
		t.Fatalf("primeira entrada deveria vir vazia, veio %s", contents(got))
	}

	sendPrivate(hub, a1, "", "a1-duvida")
	sendPrivate(hub, guest, "", "g1-duvida")
	sendPrivate(hub, prof, "a1", "a1-resposta")
	sendChat(hub, prof, "publica")

	// Atualização da página: mesmo participante, com e sem matrícula.
	if got := contents(privateHistoryOf(t, reconnect(t, hub, "a1", "2025116TADS0001", RoleAluno))); got != "[a1-duvida a1-resposta]" {
		t.Errorf("a1 = %s", got)
	}
	if got := contents(privateHistoryOf(t, reconnect(t, hub, "g1", "", RoleAluno))); got != "[g1-duvida]" {
		t.Errorf("convidado = %s", got)
	}
	// Outro aluno não recebe nada.
	if got := contents(privateHistoryOf(t, reconnect(t, hub, "a2", "2025116TADS0002", RoleAluno))); got != "[]" {
		t.Errorf("a2 = %s", got)
	}
	// O professor recebe todas, em ordem de envio, e nenhuma pública.
	if got := contents(privateHistoryOf(t, reconnect(t, hub, "prof", "", RoleProfessor))); got != "[a1-duvida g1-duvida a1-resposta]" {
		t.Errorf("professor = %s", got)
	}
}

func TestHistoricoPrivado_MesmaMatriculaEmNovoJoinNaoRecebe(t *testing.T) {
	hub := newHub("sala-hist-matricula", nil)
	a1 := reconnect(t, hub, "a1", "2025116TADS0001", RoleAluno)
	sendPrivate(hub, a1, "", "segredo")
	hub.leave(a1)
	hub.exec(func() {})

	outro := reconnect(t, hub, "a1-novo", "2025116TADS0001", RoleAluno)
	if got := privateHistoryOf(t, outro); len(got) != 0 {
		t.Fatalf("novo join com a mesma matrícula recebeu %s (RN-6601)", contents(got))
	}
}

func TestHistoricoPrivado_MensagensDuranteAQueda(t *testing.T) {
	hub := newHub("sala-hist-queda", nil)
	prof := reconnect(t, hub, "prof", "", RoleProfessor)
	a1 := reconnect(t, hub, "a1", "2025116TADS0001", RoleAluno)
	sendPrivate(hub, a1, "", "antes")

	hub.leave(a1)
	hub.exec(func() {})
	sendPrivate(hub, prof, "a1", "aluno caiu")
	a1 = reconnect(t, hub, "a1", "2025116TADS0001", RoleAluno)
	if got := contents(privateHistoryOf(t, a1)); got != "[antes aluno caiu]" {
		t.Errorf("aluno = %s", got)
	}

	hub.leave(prof)
	hub.exec(func() {})
	sendPrivate(hub, a1, "", "professor caiu")
	if got := contents(privateHistoryOf(t, reconnect(t, hub, "prof", "", RoleProfessor))); got != "[antes aluno caiu professor caiu]" {
		t.Errorf("professor = %s", got)
	}
}

func TestHistoricoPrivado_AlvoDesconhecidoNaoEhGuardado(t *testing.T) {
	hub := newHub("sala-hist-alvo", nil)
	prof := reconnect(t, hub, "prof", "", RoleProfessor)
	drain(prof)
	for _, target := range []string{"", "ninguem"} {
		sendPrivate(hub, prof, target, "x")
	}
	if msgs, _ := drain(prof); len(msgs) != 2 || msgs[0].Type != TypeChatMessage {
		t.Errorf("o professor deveria continuar recebendo o próprio envio, veio %+v", msgs)
	}
	sendPrivate(hub, prof, "prof", "x")
	hub.exec(func() {
		if len(hub.privateHistory) != 0 {
			t.Errorf("conversas criadas: %v", hub.privateHistory)
		}
	})
}

func TestHistoricoPrivado_FixacaoELimitePorConversa(t *testing.T) {
	hub := newHub("sala-hist-limite", nil)
	prof := reconnect(t, hub, "prof", "", RoleProfessor)
	a1 := reconnect(t, hub, "a1", "2025116TADS0001", RoleAluno)
	a2 := reconnect(t, hub, "a2", "2025116TADS0002", RoleAluno)
	sendPrivate(hub, a2, "", "outra conversa")
	sendPrivate(hub, a1, "", "m0")
	sendPrivate(hub, a1, "", "m1")

	var ids []string
	hub.exec(func() {
		for _, e := range hub.privateHistory["a1"] {
			ids = append(ids, e.msg.MessageID)
		}
	})
	pinPrivateMsg(hub, prof, "a1", ids[0], true)
	pinPrivateMsg(hub, prof, "a1", ids[1], true)
	pinPrivateMsg(hub, prof, "a1", ids[1], false)

	a1 = reconnect(t, hub, "a1", "2025116TADS0001", RoleAluno)
	got := privateHistoryOf(t, a1)
	if len(got) != 2 || !got[0].Pinned || got[1].Pinned {
		t.Fatalf("fixação não veio no histórico: %+v", got)
	}

	for i := 2; i <= maxPrivateHistory; i++ {
		sendPrivate(hub, a1, "", fmt.Sprintf("m%d", i))
	}
	got = privateHistoryOf(t, reconnect(t, hub, "a1", "2025116TADS0001", RoleAluno))
	if len(got) != maxPrivateHistory || got[0].Content != "m1" || got[len(got)-1].Content != "m200" {
		t.Fatalf("limite: %d mensagens, de %q a %q", len(got), got[0].Content, got[len(got)-1].Content)
	}
	hub.exec(func() {
		if len(hub.pinnedPrivate["a1"]) != 0 {
			t.Error("a fixada que saiu do histórico deveria liberar a vaga")
		}
		if len(hub.privateHistory["a2"]) != 1 {
			t.Error("o limite de uma conversa afetou a outra")
		}
	})
}

func TestHistoricoPrivado_PainelNaoAlcancaEEncerramentoDescarta(t *testing.T) {
	hub := newHub("sala-hist-painel", nil)
	a1 := reconnect(t, hub, "a1", "2025116TADS0001", RoleAluno)
	sendPrivate(hub, a1, "", "segredo")

	snap, err := hub.Snapshot()
	if err != nil || len(snap.Messages) != 0 {
		t.Fatalf("Snapshot expôs %+v, %v (RN-6602)", snap.Messages, err)
	}
	var id string
	hub.exec(func() { id = hub.privateHistory["a1"][0].msg.MessageID })
	if _, err := hub.DeleteMessage(id); err != ErrMessageNotFound {
		t.Fatalf("DeleteMessage de privada = %v, want ErrMessageNotFound", err)
	}

	hub.BroadcastRoomClosed()
	<-hub.done
	if hub.privateHistory != nil {
		t.Error("o histórico privado deveria ser descartado no encerramento (RF-6610)")
	}
}

// Pior caso prático da reconexão do professor: 50 conversas cheias numa mensagem só.
func TestHistoricoPrivado_ProfessorCom50ConversasCheias(t *testing.T) {
	hub := newHub("sala-hist-cheia", nil)
	hub.exec(func() {
		for s := 0; s < 50; s++ {
			for i := 0; i < maxPrivateHistory; i++ {
				hub.storePrivate(fmt.Sprintf("a%02d", s), ChatRecvPayload{
					MessageID: hubNewID(), ParticipantID: fmt.Sprintf("a%02d", s), Name: "Aluno de Teste", Role: RoleAluno,
					StudentID: "2025116TADS0001", Content: "Professor, não entendi a parte do laço, pode repetir?",
					IsPrivate: true, TargetID: "prof", SentAt: "2026-12-26T12:00:00Z",
				})
			}
		}
	})
	prof := modClient(hub, "prof", "", RoleProfessor, "")
	hub.exec(func() { hub.sendPrivateHistory(prof) })
	raw := <-prof.send
	var m WsMessage
	var p ChatHistoryPayload
	if json.Unmarshal(raw, &m) != nil || json.Unmarshal(m.Payload, &p) != nil || len(p.Messages) != 50*maxPrivateHistory {
		t.Fatalf("histórico incompleto: %d mensagens", len(p.Messages))
	}
	t.Logf("50 conversas de %d mensagens: %.1f MB", maxPrivateHistory, float64(len(raw))/1e6)
}
