package webrtc

import (
	"sync"
	"testing"
	"time"

	"github.com/pion/webrtc/v3"
)

// Controle de keyframes (059/T5903, RF-5908 e RF-5909).

type pliCounter struct {
	mu sync.Mutex
	n  int
}

func (c *pliCounter) write(uint32) {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
}

func (c *pliCounter) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

func roomWithPLICounter(t *testing.T) (*Room, *pliCounter) {
	t.Helper()
	room := newTestRoom(t)
	old := keyFrameCooldown
	keyFrameCooldown = 100 * time.Millisecond
	t.Cleanup(func() { keyFrameCooldown = old })

	counter := &pliCounter{}
	room.mu.Lock()
	room.layers[""] = &publisherLayer{ssrc: 1234}
	room.pliWriter = counter.write
	room.mu.Unlock()
	return room, counter
}

func TestKeyframes_PedidosNoIntervaloViramUmSo(t *testing.T) {
	room, counter := roomWithPLICounter(t)

	for i := 0; i < 10; i++ {
		room.RequestKeyFrame()
	}
	if got := counter.count(); got != 1 {
		t.Fatalf("PLIs imediatos = %d, want 1", got)
	}
	time.Sleep(250 * time.Millisecond)
	if got := counter.count(); got != 2 {
		t.Fatalf("PLIs depois do intervalo = %d, want 2 (os 9 pedidos agrupados num só)", got)
	}
}

func TestKeyframes_OfertaDoAlunoNaoPedeKeyframe(t *testing.T) {
	room, counter := roomWithPLICounter(t)
	addLocalTrack(t, room, webrtc.RTPCodecTypeVideo)

	for _, id := range []string{"aluno-1", "aluno-2", "aluno-3"} {
		if _, err := room.createSubscriberOffer(id, "prof"); err != nil {
			t.Fatalf("oferta de %s: %v", id, err)
		}
	}
	time.Sleep(150 * time.Millisecond)
	if got := counter.count(); got != 0 {
		t.Fatalf("criar ofertas não deve pedir keyframe; PLIs = %d", got)
	}
}

func TestKeyframes_SemKeyframePeriodico(t *testing.T) {
	room, counter := roomWithPLICounter(t)
	addLocalTrack(t, room, webrtc.RTPCodecTypeVideo)
	if _, err := room.createSubscriberOffer("aluno-1", "prof"); err != nil {
		t.Fatalf("oferta: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if got := counter.count(); got != 0 {
		t.Fatalf("sem pedidos não há PLI; PLIs = %d", got)
	}
}
