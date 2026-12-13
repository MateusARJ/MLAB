package signaling

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
)

// Mídia do aluno que resiste à queda da sinalização e reinício de ICE no hub (059/T5904).

type mediaRecordingSFU struct {
	keyframeCountingSFU
	mu       sync.Mutex
	calls    []string
	restarts map[string]bool
}

func (s *mediaRecordingSFU) record(call string) {
	s.mu.Lock()
	s.calls = append(s.calls, call)
	s.mu.Unlock()
}

func (s *mediaRecordingSFU) CreateSubscriberOffer(_, id, _ string) (string, error) {
	s.record("offer:" + id)
	return "sdp-nova", nil
}

func (s *mediaRecordingSFU) RestartSubscriberICE(_, id string) (string, error) {
	s.record("restart:" + id)
	if s.restarts[id] {
		return "sdp-restart", nil
	}
	return "", errors.New("sem conexão")
}

func (s *mediaRecordingSFU) SubscriberLeft(_, id string)     { s.record("left:" + id) }
func (s *mediaRecordingSFU) SubscriberReturned(_, id string) { s.record("returned:" + id) }
func (s *mediaRecordingSFU) RecordQualityReport(_, id string, fps, freezes int64) {
	s.record(fmt.Sprintf("quality:%s:%d:%d", id, fps, freezes))
}

func (s *mediaRecordingSFU) recorded() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

func offerSDP(t *testing.T, c *Client) string {
	t.Helper()
	m, ok := findMsg(mustDrain(c), TypeOffer)
	if !ok {
		t.Fatal("esperava uma offer")
	}
	var p SDPPayload
	_ = json.Unmarshal(m.Payload, &p)
	return p.SDP
}

func TestMidiaDoAluno_ReinicioDeICEESaida(t *testing.T) {
	sfu := &mediaRecordingSFU{restarts: map[string]bool{"aluno-1": true}}
	hub := newHub("sala-midia-059", sfu)
	t.Cleanup(func() { hub.BroadcastRoomClosed() })

	prof := newSessionTestClient(hub, "prof-1", "", RoleProfessor)
	join(t, hub, prof)
	hub.exec(func() { hub.onPublishRequest(prof) })

	a1 := newSessionTestClient(hub, "aluno-1", "2026ABCD0001", RoleAluno)
	a2 := newSessionTestClient(hub, "aluno-2", "2026ABCD0002", RoleAluno)
	join(t, hub, a1)
	join(t, hub, a2)
	drain(a1)
	drain(a2)

	restart := func(c *Client) {
		hub.exec(func() {
			hub.route(&envelope{client: c, msg: WsMessage{Type: TypeSubscribeRequest, Payload: mustMarshal(SubscribeRequestPayload{ICERestart: true})}})
		})
	}
	restart(a1)
	if got := offerSDP(t, a1); got != "sdp-restart" {
		t.Fatalf("aluno com conexão recebe a oferta de ICE restart, veio %q", got)
	}
	restart(a2)
	if got := offerSDP(t, a2); got != "sdp-nova" {
		t.Fatalf("sem conexão, o pedido vira assinatura normal, veio %q", got)
	}

	hub.exec(func() { hub.onUnregister(a1) })
	again := newSessionTestClient(hub, "aluno-1", "2026ABCD0001", RoleAluno)
	join(t, hub, again)

	want := []string{"returned:aluno-1", "returned:aluno-2", "restart:aluno-1", "restart:aluno-2", "offer:aluno-2", "left:aluno-1", "returned:aluno-1"}
	got := sfu.recorded()
	if len(got) != len(want) {
		t.Fatalf("chamadas = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("chamadas = %v, want %v", got, want)
		}
	}
}
