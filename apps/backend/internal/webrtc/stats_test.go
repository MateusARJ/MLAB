package webrtc

import (
	"math"
	"testing"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v3"
)

// 058/RF-5815: bitrate por diferença de bytes, com intervalo mínimo de 1 s.
func TestNextBytesSample(t *testing.T) {
	t0 := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s := nextBytesSample(bytesSample{}, false, 1000, t0)
	if s.bitrate != 0 || s.bytes != 1000 {
		t.Fatalf("primeira amostra = %+v", s)
	}
	mid := nextBytesSample(s, true, 5000, t0.Add(500*time.Millisecond))
	if mid != s {
		t.Fatal("antes de 1 s a amostra anterior se mantém")
	}
	s2 := nextBytesSample(s, true, 1000+250_000, t0.Add(2*time.Second))
	if math.Abs(s2.bitrate-1000) > 0.001 { // 250 kB em 2 s = 1000 kbps
		t.Fatalf("bitrate = %v, want 1000", s2.bitrate)
	}
	reset := nextBytesSample(s2, true, 10, t0.Add(3*time.Second))
	if reset.bitrate != 0 || reset.bytes != 10 {
		t.Fatal("contador reiniciado começa do zero")
	}
}

// 058/RF-5815, RF-5820: métricas e fechamento de um aluno com PeerConnection na SFU.
func TestRoom_SubscriberStatsECloseSubscriber(t *testing.T) {
	room := newTestRoom(t)
	addLocalTrack(t, room, webrtc.RTPCodecTypeVideo)
	if _, err := room.createSubscriberOffer("aluno-01", "prof-01"); err != nil {
		t.Fatalf("oferta: %v", err)
	}

	room.recordReceiverReport("aluno-01", &rtcp.ReceiverReport{Reports: []rtcp.ReceptionReport{{FractionLost: 64, Jitter: 900}}})
	room.recordReceiverReport("aluno-01", &rtcp.ReceiverReport{}) // sem bloco: ignorado

	stats := room.subscriberStats(time.Now())
	st, ok := stats["aluno-01"]
	if !ok {
		t.Fatalf("métricas sem o aluno: %+v", stats)
	}
	if st.ConnectionState == "" || st.PacketLoss != 0.25 || st.JitterMs != 10 {
		t.Fatalf("métricas = %+v", st)
	}

	if st.Layer != "" || st.LayerReason != "" {
		t.Fatalf("sem vídeo entregue, camada vazia: %+v", st)
	}

	room.closeSubscriber("aluno-01")
	if _, ok := room.subscriberStats(time.Now())["aluno-01"]; ok {
		t.Fatal("aluno fechado não deveria ter métricas")
	}
	room.mu.RLock()
	_, still := room.subscribers["aluno-01"]
	room.mu.RUnlock()
	if still {
		t.Fatal("CloseSubscriber deveria remover a PeerConnection")
	}
	room.closeSubscriber("inexistente") // sem efeito
}

// 059/RF-5914: a camada entregue e o motivo da última troca vão para o painel; sem simulcast, a camada é f.
func TestRoom_SubscriberStatsMostraACamada(t *testing.T) {
	room, _ := roomWithLayers(t, "q", "h", "f")
	if _, err := room.createSubscriberOffer("aluno-1", "prof"); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	h := room.layers["h"]
	room.layerReason["aluno-1"] = reasonLoss
	video := room.videos["aluno-1"]
	room.mu.Unlock()
	video.writeFrom(h, layerPacket(1, 1, "h"), true, time.Now())

	st := room.subscriberStats(time.Now())["aluno-1"]
	if st.Layer != "h" || st.LayerReason != reasonLoss {
		t.Fatalf("camada = %q (%q), want h (loss)", st.Layer, st.LayerReason)
	}

	single, _ := roomWithLayers(t, "")
	if _, err := single.createSubscriberOffer("aluno-2", "prof"); err != nil {
		t.Fatal(err)
	}
	single.mu.RLock()
	only, v2 := single.layers[""], single.videos["aluno-2"]
	single.mu.RUnlock()
	v2.writeFrom(only, layerPacket(1, 1, "x"), true, time.Now())
	if got := single.subscriberStats(time.Now())["aluno-2"].Layer; got != "f" {
		t.Fatalf("sem simulcast a camada aparece como f, veio %q", got)
	}
}

func TestSFUService_SubscriberStatsSalaInexistente(t *testing.T) {
	sfu, err := NewSFUService(Config{UDPPortMin: 50600, UDPPortMax: 50650})
	if err != nil {
		t.Fatal(err)
	}
	if got := sfu.SubscriberStats("nao-existe"); len(got) != 0 {
		t.Fatalf("sala inexistente = %+v", got)
	}
	sfu.CloseSubscriber("nao-existe", "x")
}
