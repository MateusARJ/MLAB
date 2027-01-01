package webrtc

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v3"
)

// Recepção do simulcast na SFU (059/T5906).

const (
	sdesMidURI         = "urn:ietf:params:rtp-hdrext:sdes:mid"
	sdesRTPStreamIDURI = "urn:ietf:params:rtp-hdrext:sdes:rtp-stream-id"
)

// testPublisher é um professor Pion que publica vídeo VP8 numa ou em várias camadas.
type testPublisher struct {
	pc     *webrtc.PeerConnection
	tracks []*webrtc.TrackLocalStaticRTP
	midID  uint8
	ridID  uint8
	stop   chan struct{}
	done   sync.WaitGroup
}

// newTestPublisher cria o professor; sem rids, publica uma camada só, sem simulcast.
func newTestPublisher(t *testing.T, rids ...string) *testPublisher {
	t.Helper()
	m := &webrtc.MediaEngine{}
	if err := m.RegisterDefaultCodecs(); err != nil {
		t.Fatal(err)
	}
	if err := webrtc.ConfigureSimulcastExtensionHeaders(m); err != nil {
		t.Fatal(err)
	}
	registry := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(m, registry); err != nil {
		t.Fatal(err)
	}
	pc, err := webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithInterceptorRegistry(registry)).
		NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	p := &testPublisher{pc: pc, stop: make(chan struct{})}
	t.Cleanup(p.close)

	codec := webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000}
	if len(rids) == 0 {
		track, err := webrtc.NewTrackLocalStaticRTP(codec, "video", "prof")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pc.AddTrack(track); err != nil {
			t.Fatal(err)
		}
		p.tracks = append(p.tracks, track)
		return p
	}

	var sender *webrtc.RTPSender
	for i, rid := range rids {
		track, err := webrtc.NewTrackLocalStaticRTP(codec, "video", "prof", webrtc.WithRTPStreamID(rid))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if sender, err = pc.AddTrack(track); err != nil {
				t.Fatal(err)
			}
		} else if err := sender.AddEncoding(track); err != nil {
			t.Fatal(err)
		}
		p.tracks = append(p.tracks, track)
	}
	for _, ext := range sender.GetParameters().HeaderExtensions {
		switch ext.URI {
		case sdesMidURI:
			p.midID = uint8(ext.ID)
		case sdesRTPStreamIDURI:
			p.ridID = uint8(ext.ID)
		}
	}
	return p
}

// publishTo faz a oferta à SFU, aplica a resposta e espera a mídia conectar.
func (p *testPublisher) publishTo(t *testing.T, sfu *SFUService, roomID, publisherID string) {
	t.Helper()
	offer, err := p.pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gather := webrtc.GatheringCompletePromise(p.pc)
	if err := p.pc.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	<-gather
	answer, err := sfu.HandlePublisherOffer(roomID, publisherID, p.pc.LocalDescription().SDP)
	if err != nil {
		t.Fatalf("HandlePublisherOffer: %v", err)
	}
	if err := checkHostCandidates(answer); err != nil {
		t.Fatalf("resposta ao publisher: %v", err)
	}
	if err := p.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer}); err != nil {
		t.Fatal(err)
	}
	if err := waitPCConnected(p.pc, 10*time.Second); err != nil {
		t.Fatalf("publisher sem conexão: %v", err)
	}
}

// sendFrames envia um quadro VP8 de um pacote por camada a cada 20 ms; keyframe é o primeiro de cada camada e um a
// cada 25 quadros.
func (p *testPublisher) sendFrames(t *testing.T) {
	t.Helper()
	p.done.Add(1)
	go func() {
		defer p.done.Done()
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		var frame uint16
		for {
			select {
			case <-p.stop:
				return
			case <-ticker.C:
			}
			for _, track := range p.tracks {
				pkt := &rtp.Packet{
					Header: rtp.Header{
						Version: 2, SequenceNumber: frame, Timestamp: uint32(frame) * 1800, Marker: true,
					},
					Payload: append(vp8Frame(frame%25 == 0), track.RID()...),
				}
				if track.RID() != "" {
					_ = pkt.Header.SetExtension(p.midID, []byte("0"))
					_ = pkt.Header.SetExtension(p.ridID, []byte(track.RID()))
				}
				_ = track.WriteRTP(pkt)
			}
			frame++
		}
	}()
}

func (p *testPublisher) close() {
	select {
	case <-p.stop:
	default:
		close(p.stop)
	}
	p.done.Wait()
	_ = p.pc.Close()
}

// vp8Frame monta o payload de um quadro VP8 inteiro num pacote: descritor com S=1 e PID=0, e o bit P do cabeçalho
// do quadro em 0 no keyframe.
func vp8Frame(key bool) []byte {
	header := byte(0x01)
	if key {
		header = 0x00
	}
	return []byte{0x10, header, 0x00, 0x00, 0x9d, 0x01, 0x2a}
}

func waitPCConnected(pc *webrtc.PeerConnection, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		switch pc.ConnectionState() {
		case webrtc.PeerConnectionStateConnected:
			return nil
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
			return fmt.Errorf("estado %s; %s", pc.ConnectionState(), describeConnection(pc))
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("timeout (estado %s); %s", pc.ConnectionState(), describeConnection(pc))
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("tempo esgotado esperando: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func layerRIDs(room *Room) map[string]bool {
	room.mu.RLock()
	defer room.mu.RUnlock()
	out := make(map[string]bool, len(room.layers))
	for rid := range room.layers {
		out[rid] = true
	}
	return out
}

// newSimulcastSFU cria uma SFU na faixa ports..ports+100. As faixas dos testes ficam entre 20000 e 32000: abaixo da
// faixa dinâmica do Windows (49152+), onde o Hyper-V/WinNAT reserva blocos de portas, e da do Linux (32768+)
// (067/RF-6701).
func newSimulcastSFU(t *testing.T, ports uint16) (*SFUService, *atomic.Int32) {
	t.Helper()
	sfu, err := NewSFUService(Config{UDPPortMin: ports, UDPPortMax: ports + 100})
	if err != nil {
		t.Fatal(err)
	}
	ready := &atomic.Int32{}
	sfu.SetOnTrackReady(func(string) { ready.Add(1) })
	return sfu, ready
}

func TestSimulcast_SFUGuardaAsTresCamadas(t *testing.T) {
	sfu, ready := newSimulcastSFU(t, 20700)
	defer sfu.RoomClosed("sala-simulcast")

	pub := newTestPublisher(t, "q", "h", "f")
	pub.publishTo(t, sfu, "sala-simulcast", "prof")
	pub.sendFrames(t)

	room, _ := sfu.getRoom("sala-simulcast")
	waitFor(t, 10*time.Second, "as camadas q, h e f", func() bool {
		got := layerRIDs(room)
		return got["q"] && got["h"] && got["f"]
	})
	time.Sleep(200 * time.Millisecond)
	if n := ready.Load(); n != 1 {
		t.Fatalf("stream-started deve sair uma vez por publicação, saiu %d", n)
	}
	room.mu.RLock()
	hasVideo := room.videoCodec != nil
	room.mu.RUnlock()
	if !hasVideo {
		t.Fatal("a sala deveria ter vídeo para os alunos")
	}
}

func TestSimulcast_SemSimulcastViraCamadaUnica(t *testing.T) {
	sfu, ready := newSimulcastSFU(t, 20820)
	defer sfu.RoomClosed("sala-camada-unica")

	pub := newTestPublisher(t)
	pub.publishTo(t, sfu, "sala-camada-unica", "prof")
	pub.sendFrames(t)

	room, _ := sfu.getRoom("sala-camada-unica")
	waitFor(t, 10*time.Second, "a camada única", func() bool { return layerRIDs(room)[""] })
	if got := layerRIDs(room); len(got) != 1 {
		t.Fatalf("sem simulcast, uma camada só; veio %v", got)
	}
	time.Sleep(200 * time.Millisecond)
	if n := ready.Load(); n != 1 {
		t.Fatalf("stream-started deve sair uma vez, saiu %d", n)
	}
}

func TestSimulcast_EstimadorDeBandaPorConexaoComSalasEmParalelo(t *testing.T) {
	sfu, _ := newSimulcastSFU(t, 20940)
	const rooms, students = 4, 6

	var wg sync.WaitGroup
	for i := 0; i < rooms; i++ {
		roomID := fmt.Sprintf("sala-%d", i)
		room := sfu.getOrCreateRoom(roomID)
		addLocalTrack(t, room, webrtc.RTPCodecTypeVideo)
		defer sfu.RoomClosed(roomID)
		for j := 0; j < students; j++ {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				if _, err := room.createSubscriberOffer(id, "prof"); err != nil {
					t.Errorf("oferta de %s: %v", id, err)
				}
			}(fmt.Sprintf("aluno-%d", j))
		}
	}
	wg.Wait()

	seen := map[cc.BandwidthEstimator]string{}
	for i := 0; i < rooms; i++ {
		room, _ := sfu.getRoom(fmt.Sprintf("sala-%d", i))
		room.mu.RLock()
		for id := range room.subscribers {
			est := room.estimators[id]
			if est == nil {
				t.Errorf("sala-%d/%s sem estimador de banda", i, id)
				continue
			}
			if other, dup := seen[est]; dup {
				t.Errorf("sala-%d/%s divide o estimador com %s", i, id, other)
			}
			seen[est] = fmt.Sprintf("sala-%d/%s", i, id)
		}
		room.mu.RUnlock()
	}
	if len(seen) != rooms*students {
		t.Fatalf("estimadores distintos = %d, want %d", len(seen), rooms*students)
	}

	// Remover o aluno apaga o estimador dele.
	room, _ := sfu.getRoom("sala-0")
	room.closeSubscriber("aluno-0")
	room.mu.RLock()
	_, left := room.estimators["aluno-0"]
	room.mu.RUnlock()
	if left {
		t.Fatal("o estimador do aluno removido deveria sair da sala")
	}
}

// testSubscriber é um aluno Pion que guarda os pacotes de vídeo recebidos, com a camada de origem (o último byte do
// payload do testPublisher).
type testSubscriber struct {
	pc   *webrtc.PeerConnection
	mu   sync.Mutex
	pkts []recordedPacket
}

func connectTestSubscriber(t *testing.T, sfu *SFUService, roomID, id string) *testSubscriber {
	t.Helper()
	offer, err := sfu.CreateSubscriberOffer(roomID, id, "prof")
	if err != nil {
		t.Fatalf("oferta do aluno: %v", err)
	}
	if err := checkHostCandidates(offer); err != nil {
		t.Fatalf("oferta do aluno: %v", err)
	}
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	s := &testSubscriber{pc: pc}
	t.Cleanup(func() { _ = pc.Close() })
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() != webrtc.RTPCodecTypeVideo {
			return
		}
		for {
			pkt, _, err := track.ReadRTP()
			if err != nil {
				return
			}
			tag := ""
			if n := len(pkt.Payload); n > 0 {
				tag = string(pkt.Payload[n-1:])
			}
			s.mu.Lock()
			s.pkts = append(s.pkts, recordedPacket{seq: pkt.SequenceNumber, ts: pkt.Timestamp, payload: tag})
			s.mu.Unlock()
		}
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		t.Fatal(err)
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gather := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		t.Fatal(err)
	}
	<-gather
	if err := sfu.HandleSubscriberAnswer(roomID, id, pc.LocalDescription().SDP); err != nil {
		t.Fatalf("answer do aluno: %v", err)
	}
	if err := waitPCConnected(pc, 10*time.Second); err != nil {
		t.Fatalf("aluno sem conexão: %v", err)
	}
	return s
}

func (s *testSubscriber) count(tag string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, p := range s.pkts {
		if p.payload == tag {
			n++
		}
	}
	return n
}

func (s *testSubscriber) packets() []recordedPacket {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recordedPacket(nil), s.pkts...)
}

func TestSimulcast_AlunoRecebeUmaCamadaETrocaSemSalto(t *testing.T) {
	sfu, _ := newSimulcastSFU(t, 21060)
	defer sfu.RoomClosed("sala-troca")

	pub := newTestPublisher(t, "q", "h", "f")
	pub.publishTo(t, sfu, "sala-troca", "prof")
	pub.sendFrames(t)
	room, _ := sfu.getRoom("sala-troca")
	waitFor(t, 10*time.Second, "as três camadas", func() bool { return len(layerRIDs(room)) == 3 })

	sub := connectTestSubscriber(t, sfu, "sala-troca", "aluno-1")
	waitFor(t, 10*time.Second, "vídeo da camada h", func() bool { return sub.count("h") >= 10 })
	if n := sub.count("q") + sub.count("f"); n != 0 {
		t.Fatalf("o aluno entra em h e não deveria receber outra camada; recebeu %d pacote(s)", n)
	}

	// A SFU escolhe f para o aluno (na T5908, pela regra de camada).
	room.mu.Lock()
	video := room.videos["aluno-1"]
	video.mu.Lock()
	video.want = "f"
	video.mu.Unlock()
	room.retargetLocked()
	room.mu.Unlock()
	waitFor(t, 5*time.Second, "vídeo da camada f", func() bool { return sub.count("f") >= 10 })

	pkts := sub.packets()
	switchAt := -1
	for i, p := range pkts {
		if p.payload == "f" {
			switchAt = i
			break
		}
	}
	for _, p := range pkts[switchAt:] {
		if p.payload != "f" {
			t.Fatalf("depois da troca chegou pacote de %q", p.payload)
		}
	}
	for i := 1; i < len(pkts); i++ {
		if pkts[i].seq != pkts[i-1].seq+1 {
			t.Fatalf("sequência com salto no pacote %d (%q): %d depois de %d", i, pkts[i].payload, pkts[i].seq, pkts[i-1].seq)
		}
		if !tsNewer(pkts[i].ts, pkts[i-1].ts) && pkts[i].ts != pkts[i-1].ts {
			t.Fatalf("timestamp voltou no pacote %d: %d depois de %d", i, pkts[i].ts, pkts[i-1].ts)
		}
	}
}
