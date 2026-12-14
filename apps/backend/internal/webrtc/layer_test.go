package webrtc

import (
	"sync"
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v3"
)

// Encaminhador por aluno com troca em keyframe (059/T5907).

type recordedPacket struct {
	seq     uint16
	ts      uint32
	payload string
}

type rtpRecorder struct {
	mu   sync.Mutex
	pkts []recordedPacket
}

func (r *rtpRecorder) WriteRTP(p *rtp.Packet) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pkts = append(r.pkts, recordedPacket{seq: p.SequenceNumber, ts: p.Timestamp, payload: string(p.Payload)})
	return nil
}

func (r *rtpRecorder) all() []recordedPacket {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recordedPacket(nil), r.pkts...)
}

func layerPacket(seq uint16, ts uint32, tag string) *rtp.Packet {
	return &rtp.Packet{Header: rtp.Header{Version: 2, SequenceNumber: seq, Timestamp: ts}, Payload: []byte(tag)}
}

func TestClosestLayer(t *testing.T) {
	q, h, f, single := &publisherLayer{rid: "q"}, &publisherLayer{rid: "h"}, &publisherLayer{rid: "f"}, &publisherLayer{}
	cases := []struct {
		want      string
		available map[string]*publisherLayer
		expect    string
	}{
		{"h", map[string]*publisherLayer{"q": q, "h": h, "f": f}, "h"},
		{"h", map[string]*publisherLayer{"q": q, "f": f}, "q"}, // empate: a menor
		{"f", map[string]*publisherLayer{"q": q, "h": h}, "h"},
		{"q", map[string]*publisherLayer{"f": f}, "f"},
		{"h", map[string]*publisherLayer{"": single}, ""}, // sem simulcast: a camada única
		{"h", map[string]*publisherLayer{}, "h"},
	}
	for _, c := range cases {
		if got := closestLayer(c.want, c.available); got != c.expect {
			t.Errorf("closestLayer(%q, %v) = %q, want %q", c.want, c.available, got, c.expect)
		}
	}
}

func TestSubscriberVideo_ComecaNoKeyframeDaCamadaDeEntrada(t *testing.T) {
	q, h, f := &publisherLayer{rid: "q"}, &publisherLayer{rid: "h"}, &publisherLayer{rid: "f"}
	rec := &rtpRecorder{}
	v := newSubscriberVideo(rec, 90000)
	v.retarget(map[string]*publisherLayer{"q": q, "h": h, "f": f})
	now := time.Now()

	v.writeFrom(h, layerPacket(100, 9000, "h-delta"), false, now) // antes do keyframe: nada
	v.writeFrom(f, layerPacket(500, 7000, "f-key"), true, now)    // keyframe de outra camada: nada
	v.writeFrom(q, layerPacket(900, 3000, "q-key"), true, now)
	if !v.writeFrom(h, layerPacket(101, 9000, "h-key"), true, now) {
		t.Fatal("o keyframe da camada de entrada deveria iniciar o vídeo")
	}
	v.writeFrom(h, layerPacket(102, 10500, "h-delta"), false, now)
	v.writeFrom(f, layerPacket(501, 8500, "f-delta"), false, now)

	got := rec.all()
	want := []recordedPacket{{101, 9000, "h-key"}, {102, 10500, "h-delta"}}
	if len(got) != len(want) {
		t.Fatalf("pacotes escritos = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pacote %d = %+v, want %+v (a primeira camada mantém os números do professor)", i, got[i], want[i])
		}
	}
}

func TestSubscriberVideo_TrocaContinuaSequenciaETimestamp(t *testing.T) {
	h, f := &publisherLayer{rid: "h"}, &publisherLayer{rid: "f"}
	layers := map[string]*publisherLayer{"h": h, "f": f}
	rec := &rtpRecorder{}
	v := newSubscriberVideo(rec, 90000)
	v.retarget(layers)
	t0 := time.Now()

	v.writeFrom(h, layerPacket(65534, 4294960000, "h-key"), true, t0)
	v.writeFrom(h, layerPacket(65535, 4294961500, "h1"), false, t0.Add(16*time.Millisecond))

	// A SFU escolhe f: até o keyframe de f, o aluno continua em h.
	v.mu.Lock()
	v.want = "f"
	v.mu.Unlock()
	if _, changed := v.retarget(layers); !changed {
		t.Fatal("a troca de destino deveria pedir keyframe à camada nova")
	}
	v.writeFrom(f, layerPacket(20, 777000, "f-delta"), false, t0.Add(20*time.Millisecond))
	v.writeFrom(h, layerPacket(0, 4294963000, "h2"), false, t0.Add(33*time.Millisecond))
	if !v.writeFrom(f, layerPacket(21, 778500, "f-key"), true, t0.Add(50*time.Millisecond)) {
		t.Fatal("o keyframe de f deveria trocar a camada")
	}
	v.writeFrom(h, layerPacket(1, 4294964500, "h3"), false, t0.Add(50*time.Millisecond))
	v.writeFrom(f, layerPacket(20, 777000, "f-atrasado"), false, t0.Add(51*time.Millisecond))
	v.writeFrom(f, layerPacket(22, 780000, "f1"), false, t0.Add(66*time.Millisecond))

	got := rec.all()
	tags := []string{"h-key", "h1", "h2", "f-key", "f1"}
	if len(got) != len(tags) {
		t.Fatalf("pacotes escritos = %+v", got)
	}
	for i, tag := range tags {
		if got[i].payload != tag {
			t.Fatalf("pacote %d = %q, want %q", i, got[i].payload, tag)
		}
		if i > 0 && got[i].seq != got[i-1].seq+1 {
			t.Fatalf("sequência com salto em %q: %d depois de %d", tag, got[i].seq, got[i-1].seq)
		}
	}
	// h2 tem ts 4294963000; o keyframe de f vem 17 ms depois (1530 tiques) e f1 mantém o passo de f (1500).
	if want := uint32(4294963000 + 1530); got[3].ts != want {
		t.Fatalf("timestamp do keyframe de f = %d, want %d", got[3].ts, want)
	}
	if got[4].ts-got[3].ts != 1500 {
		t.Fatalf("passo de timestamp em f = %d, want 1500", got[4].ts-got[3].ts)
	}
}

func TestSubscriberVideo_CamadaDeOutraPublicacaoNaoEntra(t *testing.T) {
	oldH, newH := &publisherLayer{rid: "h"}, &publisherLayer{rid: "h"}
	rec := &rtpRecorder{}
	v := newSubscriberVideo(rec, 90000)
	v.retarget(map[string]*publisherLayer{"h": oldH})
	now := time.Now()
	v.writeFrom(oldH, layerPacket(10, 1000, "velho-key"), true, now)

	// Troca de fonte: a camada h nova tem outra identidade; a troca acontece no keyframe dela, sem salto.
	if _, changed := v.retarget(map[string]*publisherLayer{"h": newH}); !changed {
		t.Fatal("a camada nova deveria pedir keyframe")
	}
	v.writeFrom(newH, layerPacket(5000, 50, "novo-delta"), false, now)
	v.writeFrom(newH, layerPacket(5001, 60, "novo-key"), true, now.Add(time.Millisecond))

	got := rec.all()
	if len(got) != 2 || got[1].payload != "novo-key" || got[1].seq != 11 {
		t.Fatalf("pacotes escritos = %+v", got)
	}
}

// roomWithLayers cria uma sala com as camadas indicadas e um contador de PLI por SSRC.
func roomWithLayers(t *testing.T, rids ...string) (*Room, *ssrcCounter) {
	t.Helper()
	room := newTestRoom(t)
	old := keyFrameCooldown
	keyFrameCooldown = 100 * time.Millisecond
	t.Cleanup(func() { keyFrameCooldown = old })

	counter := &ssrcCounter{n: map[uint32]int{}}
	room.mu.Lock()
	for i, rid := range rids {
		room.layers[rid] = &publisherLayer{rid: rid, ssrc: uint32(1000 + i), mimeType: webrtc.MimeTypeVP8}
	}
	room.pliWriter = counter.write
	room.mu.Unlock()
	addLocalTrack(t, room, webrtc.RTPCodecTypeVideo)
	return room, counter
}

type ssrcCounter struct {
	mu sync.Mutex
	n  map[uint32]int
}

func (c *ssrcCounter) write(ssrc uint32) {
	c.mu.Lock()
	c.n[ssrc]++
	c.mu.Unlock()
}

func (c *ssrcCounter) get(ssrc uint32) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n[ssrc]
}

func TestKeyframes_PLISoNaCamadaDoAluno(t *testing.T) {
	room, counter := roomWithLayers(t, "q", "h", "f") // SSRCs 1000, 1001, 1002
	if _, err := room.createSubscriberOffer("aluno-1", "prof"); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 5; i++ {
		room.requestSubscriberKeyFrame("aluno-1")
	}
	if counter.get(1001) != 1 || counter.get(1000) != 0 || counter.get(1002) != 0 {
		t.Fatalf("PLI deveria ir só para h (entrada), uma vez: q=%d h=%d f=%d", counter.get(1000), counter.get(1001), counter.get(1002))
	}

	// O limitador é por camada: um pedido a f no mesmo instante não espera o intervalo de h.
	room.mu.Lock()
	room.requestLayerKeyFrameLocked(room.layers["f"])
	room.mu.Unlock()
	if counter.get(1002) != 1 {
		t.Fatalf("f deveria receber PLI na hora, recebeu %d", counter.get(1002))
	}

	time.Sleep(250 * time.Millisecond)
	if counter.get(1001) != 2 {
		t.Fatalf("os pedidos de h no intervalo deveriam virar um só no fim dele; h=%d", counter.get(1001))
	}
}

func TestKeyframes_TrocaDeDestinoPedePLISoNaCamadaNova(t *testing.T) {
	room, counter := roomWithLayers(t, "q", "f") // sem h: o aluno entra em q (empate fica na menor)
	if _, err := room.createSubscriberOffer("aluno-1", "prof"); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	room.layers["h"] = &publisherLayer{rid: "h", ssrc: 1005, mimeType: webrtc.MimeTypeVP8}
	room.retargetLocked()
	room.mu.Unlock()

	if counter.get(1005) != 1 || counter.get(1000) != 0 || counter.get(1001) != 0 {
		t.Fatalf("a chegada de h deveria pedir PLI só a h: q=%d f=%d h=%d", counter.get(1000), counter.get(1001), counter.get(1005))
	}
}

func TestSFU_SemSimulcastAlunoRecebeACamadaUnica(t *testing.T) {
	room, _ := roomWithLayers(t, "")
	if _, err := room.createSubscriberOffer("aluno-1", "prof"); err != nil {
		t.Fatal(err)
	}
	room.mu.RLock()
	target := room.videos["aluno-1"].targetRID()
	room.mu.RUnlock()
	if target != "" {
		t.Fatalf("sem simulcast o aluno fica na camada única, ficou em %q", target)
	}

	room.closeSubscriber("aluno-1")
	if videos := room.fanout.Load(); videos == nil || len(*videos) != 0 {
		t.Fatal("o encaminhador do aluno removido deveria sair da lista de envio")
	}
}
