package webrtc

import (
	"sync"
	"testing"
	"time"

	"github.com/pion/webrtc/v3"
)

// Correções da revisão do bloco A da 059 (T5905a, #193).

func newBarePC(t *testing.T) *webrtc.PeerConnection {
	t.Helper()
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	return pc
}

// Item 1: o temporizador da conexão antiga nunca fecha a conexão nova do mesmo aluno, mesmo quando a troca acontece
// ao mesmo tempo que o fechamento.
func TestRoom_TemporizadorAntigoNaoFechaConexaoNova(t *testing.T) {
	room := newTestRoom(t)
	const id = "aluno-1"

	for i := 0; i < 30; i++ {
		old, fresh := newBarePC(t), newBarePC(t)
		room.mu.Lock()
		room.subscribers[id] = old
		room.mu.Unlock()

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			room.closeSubscriberPC(id, old)
		}()
		go func() {
			defer wg.Done()
			room.mu.Lock()
			if room.subscribers[id] == old {
				room.removeSubscriberLocked(id)
				room.subscribers[id] = fresh
			}
			room.mu.Unlock()
		}()
		wg.Wait()

		room.mu.Lock()
		current := room.subscribers[id]
		room.mu.Unlock()
		if current == fresh && fresh.ConnectionState() == webrtc.PeerConnectionStateClosed {
			t.Fatalf("rodada %d: a conexão nova foi fechada pelo temporizador da antiga", i)
		}
		room.mu.Lock()
		room.removeSubscriberLocked(id)
		room.mu.Unlock()
	}
}

// Item 3: a remoção pelo painel (058) desarma os temporizadores da 059, e a conexão nova do aluno volta a ter a
// limpeza de 30 s.
func TestRoom_RemocaoPeloPainelDesarmaTemporizadores(t *testing.T) {
	room := newTestRoom(t)
	setCleanupDelay(t, 80*time.Millisecond)
	addLocalTrack(t, room, webrtc.RTPCodecTypeVideo)

	if _, err := room.createSubscriberOffer("aluno-1", "prof"); err != nil {
		t.Fatal(err)
	}
	room.mu.RLock()
	old := room.subscribers["aluno-1"]
	room.mu.RUnlock()
	room.armMediaDown("aluno-1", old)
	room.subscriberLeft("aluno-1")

	room.closeSubscriber("aluno-1") // caminho do painel: SFUService.CloseSubscriber

	room.mu.RLock()
	_, md := room.mediaDown["aluno-1"]
	_, sg := room.signalingGone["aluno-1"]
	room.mu.RUnlock()
	if md || sg {
		t.Fatalf("temporizadores órfãos depois da remoção: mediaDown=%v signalingGone=%v", md, sg)
	}

	// O aluno entra de novo (removido sem ban): a limpeza vale para a conexão nova.
	if _, err := room.createSubscriberOffer("aluno-1", "prof"); err != nil {
		t.Fatal(err)
	}
	room.mu.RLock()
	fresh := room.subscribers["aluno-1"]
	room.mu.RUnlock()
	room.armMediaDown("aluno-1", fresh)
	time.Sleep(250 * time.Millisecond)
	if hasSubscriber(room, "aluno-1") {
		t.Fatal("a conexão nova sem mídia deveria ser fechada pela limpeza")
	}
}

// Sobra de temporizador de uma conexão antiga não impede o da conexão atual.
func TestRoom_SobraDeTemporizadorAntigoNaoBloqueiaONovo(t *testing.T) {
	room := newTestRoom(t)
	setCleanupDelay(t, 80*time.Millisecond)
	old, fresh := newBarePC(t), newBarePC(t)

	room.mu.Lock()
	room.mediaDown["aluno-1"] = pcTimer{pc: old, timer: time.NewTimer(time.Hour)}
	room.subscribers["aluno-1"] = fresh
	room.mu.Unlock()

	room.armMediaDown("aluno-1", fresh)
	room.mu.RLock()
	got := room.mediaDown["aluno-1"].pc
	room.mu.RUnlock()
	if got != fresh {
		t.Fatal("o temporizador deveria ser o da conexão atual")
	}
	time.Sleep(250 * time.Millisecond)
	if hasSubscriber(room, "aluno-1") {
		t.Fatal("a conexão atual sem mídia deveria ser fechada")
	}
}
