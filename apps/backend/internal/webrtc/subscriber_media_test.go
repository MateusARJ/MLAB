package webrtc

import (
	"errors"
	"testing"
	"time"

	"github.com/pion/webrtc/v3"
)

// Mídia do aluno que resiste à queda da sinalização e reinício de ICE (059/T5904).

func TestRoom_ReinicioDeICE_NaMesmaConexao(t *testing.T) {
	room := newTestRoom(t)
	addLocalTrack(t, room, webrtc.RTPCodecTypeVideo)

	if _, err := room.restartSubscriberICE("aluno-1"); !errors.Is(err, ErrNoSubscriberPC) {
		t.Fatalf("sem conexão, want ErrNoSubscriberPC, veio %v", err)
	}

	first, err := room.createSubscriberOffer("aluno-1", "prof")
	if err != nil {
		t.Fatalf("oferta: %v", err)
	}
	room.mu.RLock()
	pc := room.subscribers["aluno-1"]
	room.mu.RUnlock()

	// Com a oferta ainda pendente, o pedido devolve a mesma oferta.
	pending, err := room.restartSubscriberICE("aluno-1")
	if err != nil || iceUfrag(t, pending) != iceUfrag(t, first) {
		t.Fatalf("oferta pendente deveria ser reaproveitada (err=%v)", err)
	}

	// Simula a answer do aluno com uma PeerConnection Pion de verdade.
	answerer, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer answerer.Close()
	if err := answerer.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: first}); err != nil {
		t.Fatal(err)
	}
	answer, err := answerer.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gather := webrtc.GatheringCompletePromise(answerer)
	if err := answerer.SetLocalDescription(answer); err != nil {
		t.Fatal(err)
	}
	<-gather
	if err := room.handleSubscriberAnswer("aluno-1", answerer.LocalDescription().SDP); err != nil {
		t.Fatalf("answer: %v", err)
	}

	restart, err := room.restartSubscriberICE("aluno-1")
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	if iceUfrag(t, restart) == iceUfrag(t, first) {
		t.Fatal("o ICE restart deveria trocar as credenciais ICE")
	}
	room.mu.RLock()
	same := room.subscribers["aluno-1"] == pc
	room.mu.RUnlock()
	if !same {
		t.Fatal("o ICE restart deveria usar a mesma PeerConnection")
	}
}

func setCleanupDelay(t *testing.T, d time.Duration) {
	t.Helper()
	old := subscriberCleanupDelay
	subscriberCleanupDelay = d
	t.Cleanup(func() { subscriberCleanupDelay = old })
}

func hasSubscriber(room *Room, id string) bool {
	room.mu.RLock()
	defer room.mu.RUnlock()
	_, ok := room.subscribers[id]
	return ok
}

func TestRoom_SaidaDaSinalizacao_FechaSoSeNaoVoltar(t *testing.T) {
	room := newTestRoom(t)
	setCleanupDelay(t, 50*time.Millisecond)
	addLocalTrack(t, room, webrtc.RTPCodecTypeVideo)
	for _, id := range []string{"volta", "some"} {
		if _, err := room.createSubscriberOffer(id, "prof"); err != nil {
			t.Fatal(err)
		}
	}

	room.subscriberLeft("volta")
	room.subscriberLeft("some")
	room.subscriberReturned("volta")
	time.Sleep(200 * time.Millisecond)

	if !hasSubscriber(room, "volta") {
		t.Fatal("o aluno que voltou deveria manter a mídia")
	}
	if hasSubscriber(room, "some") {
		t.Fatal("a mídia do aluno que não voltou deveria ser fechada")
	}
}

func TestRoom_MidiaCaida_FechaSoSeNaoVoltar(t *testing.T) {
	room := newTestRoom(t)
	setCleanupDelay(t, 50*time.Millisecond)
	addLocalTrack(t, room, webrtc.RTPCodecTypeVideo)
	for _, id := range []string{"volta", "some"} {
		if _, err := room.createSubscriberOffer(id, "prof"); err != nil {
			t.Fatal(err)
		}
	}
	room.mu.RLock()
	volta, some := room.subscribers["volta"], room.subscribers["some"]
	room.mu.RUnlock()

	room.armMediaDown("volta", volta)
	room.armMediaDown("some", some)
	room.cancelMediaDown("volta", volta)
	time.Sleep(200 * time.Millisecond)

	if !hasSubscriber(room, "volta") {
		t.Fatal("a conexão que voltou a connected deveria continuar")
	}
	if hasSubscriber(room, "some") {
		t.Fatal("a conexão sem mídia no prazo deveria ser fechada")
	}

	// Uma conexão nova do mesmo aluno (tracks mudaram, oferta refeita) não é fechada pelo temporizador da antiga.
	room.armMediaDown("volta", volta)
	addLocalTrack(t, room, webrtc.RTPCodecTypeAudio)
	if _, err := room.createSubscriberOffer("volta", "prof"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	room.mu.RLock()
	current := room.subscribers["volta"]
	room.mu.RUnlock()
	if current == nil || current == volta {
		t.Fatal("a conexão nova deveria existir e não ser fechada pelo temporizador da antiga")
	}
}
