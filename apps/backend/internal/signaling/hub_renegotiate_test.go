package signaling

import (
	"encoding/json"
	"testing"
)

// Testes do pedido de nova publicação quando o vídeo do professor não chega à SFU (059/T5902, RF-5905).

func publishingHub(t *testing.T) (*Hub, *Client) {
	t.Helper()
	hub := newHub("sala-renegocia", nil)
	t.Cleanup(func() { hub.BroadcastRoomClosed() })
	prof := newSessionTestClient(hub, "prof-1", "", RoleProfessor)
	join(t, hub, prof)
	hub.exec(func() { hub.onPublishRequest(prof) })
	drain(prof)
	return hub, prof
}

func renegotiations(t *testing.T, msgs []WsMessage) []PublisherRenegotiatePayload {
	t.Helper()
	var out []PublisherRenegotiatePayload
	for _, m := range msgs {
		if m.Type == TypePublisherRenegotiate {
			var p PublisherRenegotiatePayload
			if err := json.Unmarshal(m.Payload, &p); err != nil {
				t.Fatalf("payload inválido: %v", err)
			}
			out = append(out, p)
		}
	}
	return out
}

func TestRenegociacao_NoMaximoDuasAteOVideoChegar(t *testing.T) {
	hub, prof := publishingHub(t)
	aluno := newSessionTestClient(hub, "aluno-1", "2026ABCD0001", RoleAluno)
	join(t, hub, aluno)
	drain(aluno)

	for i := 0; i < 3; i++ {
		hub.exec(func() { hub.onVideoMissing() })
	}
	got := renegotiations(t, mustDrain(prof))
	if len(got) != 2 || got[0].Attempt != 1 || got[1].Attempt != 2 || got[0].Reason != "no-video" {
		t.Fatalf("renegociações = %+v, want tentativas 1 e 2 com reason no-video", got)
	}
	if r := renegotiations(t, mustDrain(aluno)); len(r) != 0 {
		t.Fatalf("o aluno não recebe publisher-renegotiate, recebeu %+v", r)
	}

	// O vídeo chegou: o contador zera e um novo sumiço volta a pedir.
	hub.exec(func() { hub.onStreamStarted() })
	drain(prof)
	hub.exec(func() { hub.onVideoMissing() })
	if got := renegotiations(t, mustDrain(prof)); len(got) != 1 || got[0].Attempt != 1 {
		t.Fatalf("depois do vídeo, renegociações = %+v, want tentativa 1", got)
	}
}

func TestRenegociacao_NaoPedeComTransmissaoPausadaOuSemProfessor(t *testing.T) {
	hub, prof := publishingHub(t)
	hub.exec(func() { hub.streamPaused = true })
	hub.exec(func() { hub.onVideoMissing() })
	if got := renegotiations(t, mustDrain(prof)); len(got) != 0 {
		t.Fatalf("com pausa não pede, veio %+v", got)
	}

	// Professor fora da sala (em reconexão): não há a quem pedir.
	hub.exec(func() { hub.streamPaused = false })
	hub.exec(func() { hub.onUnregister(prof) })
	hub.exec(func() { hub.onVideoMissing() })
	if got := renegotiations(t, mustDrain(prof)); len(got) != 0 {
		t.Fatalf("sem o professor na sala não pede, veio %+v", got)
	}
}

func TestRenegociacao_VindaDeClienteEIgnorada(t *testing.T) {
	hub, prof := publishingHub(t)
	hub.exec(func() {
		hub.route(&envelope{client: prof, msg: WsMessage{Type: TypePublisherRenegotiate, Payload: mustMarshal(PublisherRenegotiatePayload{Attempt: 1})}})
	})
	msgs := mustDrain(prof)
	if len(msgs) != 0 {
		t.Fatalf("a mensagem vinda do cliente deveria ser ignorada sem resposta, veio %+v", msgs)
	}
}

func mustDrain(c *Client) []WsMessage {
	msgs, _ := drain(c)
	return msgs
}
