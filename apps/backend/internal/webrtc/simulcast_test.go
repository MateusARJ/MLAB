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
					Payload: vp8Frame(frame%25 == 0),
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
			return fmt.Errorf("estado %s", pc.ConnectionState())
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("timeout (estado %s)", pc.ConnectionState())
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
	sfu, ready := newSimulcastSFU(t, 50700)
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
	videoTrack, top := room.videoTrack, room.layers["f"]
	ssrc := room.publisherVideoSSRC
	room.mu.RUnlock()
	if videoTrack == nil {
		t.Fatal("a sala deveria ter vídeo para os alunos")
	}
	if ssrc != top.ssrc {
		t.Fatalf("PLI deveria ir para a camada f (ssrc %d), vai para %d", top.ssrc, ssrc)
	}
}

func TestSimulcast_SemSimulcastViraCamadaUnica(t *testing.T) {
	sfu, ready := newSimulcastSFU(t, 50820)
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
	sfu, _ := newSimulcastSFU(t, 50940)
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
