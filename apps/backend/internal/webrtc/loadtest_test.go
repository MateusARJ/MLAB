//go:build loadtest

// Teste de carga real do SFU (001/T034). Fica fora do `go test ./...` normal por ser pesado.
//
// Execução:
//
//	go test -tags loadtest -run TestLoad_SFUFanout -v -count=1 -timeout 10m ./internal/webrtc/
//
// O teste sobe o SFUService real (mesma configuração de produção, faixa UDP padrão), conecta um
// publisher Pion que envia RTP VP8 sintético no bitrate/FPS do perfil 1080p@30 e N assinantes Pion
// que recebem pelo SFU. Tudo roda no mesmo processo e na mesma máquina; o tráfego passa pela pilha
// UDP do sistema operacional (IP físico detectado, igual à produção).
//
// O que ele mede de verdade: FPS e bitrate recebidos por assinante, perda pós-NACK, tempo de entrada
// (oferta do SFU → primeiro pacote), latência de encaminhamento do SFU, upload do publisher e CPU/memória
// do processo. O que ele NÃO mede: RTT e latência ponta a ponta em rede real, captura/encode/decode do
// vídeo e CPU isolada do backend (o processo inclui os clientes). Esses itens seguem como medição manual.
//
// Simulcast (059/T5912): por padrão o publisher envia as 3 camadas de C-5901 (q, h, f, com a camada f no FPS e na
// taxa pedidos) e responde ao PLI de cada camada com um keyframe dela. Os assinantes entram em h e a SFU os leva a
// f; a janela de medição começa quando todos os assinantes bons estão em f. Uma parte dos assinantes pode receber
// com perda simulada (sem NACK): eles devem descer de camada sem afetar os outros (RN-5901), e cada troca é medida
// da decisão da SFU até o keyframe da camada nova (RNF-5903).
//
// Parâmetros por ENV (padrões entre parênteses):
//
//	MLAB_LOADTEST_SUBSCRIBERS (40)  MLAB_LOADTEST_SECONDS (20)  MLAB_LOADTEST_FPS (30)
//	MLAB_LOADTEST_MBPS (4)          MLAB_LOADTEST_OUT (vazio; caminho para salvar o resultado em JSON)
//	MLAB_LOADTEST_SFU_LOGS (vazio; "1" mantém os logs do SFU)
//	MLAB_LOADTEST_SIMULCAST (1; "0" publica numa camada só, como antes da 059)
//	MLAB_LOADTEST_LIMITED_PCT (0; % de assinantes com perda simulada)  MLAB_LOADTEST_LOSS_PCT (10)
package webrtc

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v3"
)

const (
	loadRoomID      = "room-loadtest"
	loadPublisherID = "prof-loadtest"
	rtpPayloadMax   = 1100
	// payload: [descritor VP8 (1)] [cabeçalho do quadro VP8 (1)] [camada (1)] [envio em ns (8)] [índice do pacote (4)]
	// [índice do quadro (4)] [preenchimento]. O cabeçalho do quadro marca o keyframe (bit P = 0) no primeiro pacote.
	payloadHeaderLen = 1 + 1 + 1 + 8 + 4 + 4
)

// loadLayer é uma camada do publisher sintético.
type loadLayer struct {
	rid    string
	id     byte // 0 = q, 1 = h, 2 = f (ou a camada única)
	fps    int
	mbps   float64
	track  *webrtc.TrackLocalStaticRTP
	keyReq atomic.Bool
	window *sendWindow
}

// loadLayers devolve as camadas do publisher: as 3 de C-5901 em simulcast, com a f no FPS e na taxa pedidos, ou uma só.
func loadLayers(simulcast bool, fps int, mbps float64) []*loadLayer {
	if !simulcast {
		return []*loadLayer{{rid: "", id: 2, fps: fps, mbps: mbps}}
	}
	hShare, qShare, hFPS := 1.5/4, 0.5/4, 30
	if fps == 60 {
		hShare, qShare, hFPS = 2.5/6, 0.6/6, 60
	}
	return []*loadLayer{
		{rid: "q", id: 0, fps: 30, mbps: mbps * qShare},
		{rid: "h", id: 1, fps: hFPS, mbps: mbps * hShare},
		{rid: "f", id: 2, fps: fps, mbps: mbps},
	}
}

// lossyInterceptorFactory cria o interceptor que descarta uma fração dos pacotes RTP recebidos antes do gerador de
// Receiver Report, para o aluno relatar a perda à SFU como numa rede ruim.
type lossyInterceptorFactory struct{ pct int }

func (f lossyInterceptorFactory) NewInterceptor(string) (interceptor.Interceptor, error) {
	return &lossyInterceptor{pct: f.pct}, nil
}

type lossyInterceptor struct {
	interceptor.NoOp
	pct int
	n   atomic.Uint64
}

func (i *lossyInterceptor) BindRemoteStream(_ *interceptor.StreamInfo, reader interceptor.RTPReader) interceptor.RTPReader {
	return interceptor.RTPReaderFunc(func(b []byte, a interceptor.Attributes) (int, interceptor.Attributes, error) {
		for {
			n, attr, err := reader.Read(b, a)
			if err != nil || i.n.Add(1)%100 >= uint64(i.pct) {
				return n, attr, err
			}
		}
	})
}

// newLossyAPI cria a API Pion de um aluno com perda: sem NACK (a perda não é recuperada) e com Receiver Report.
func newLossyAPI(pct int) (*webrtc.API, error) {
	m := &webrtc.MediaEngine{}
	if err := m.RegisterDefaultCodecs(); err != nil {
		return nil, err
	}
	registry := &interceptor.Registry{}
	registry.Add(lossyInterceptorFactory{pct: pct})
	if err := webrtc.ConfigureRTCPReports(registry); err != nil {
		return nil, err
	}
	if err := webrtc.ConfigureTWCCSender(m, registry); err != nil {
		return nil, err
	}
	return webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithInterceptorRegistry(registry)), nil
}

// switchWatch acompanha a camada de destino e a camada recebida de cada assinante na SFU e mede cada troca, da
// decisão (o destino muda) até a camada nova chegar (RNF-5903).
type switchWatch struct {
	mu        sync.Mutex
	target    map[string]string
	pending   map[string]time.Time
	durations []float64 // ms
	downs     map[string]int
}

func (w *switchWatch) poll(room *Room) {
	room.mu.RLock()
	videos := make(map[string]*subscriberVideo, len(room.videos))
	for id, v := range room.videos {
		videos[id] = v
	}
	room.mu.RUnlock()
	now := time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	for id, v := range videos {
		v.mu.Lock()
		target, current := v.target, "-"
		if v.current != nil {
			current = v.current.rid
		}
		v.mu.Unlock()
		if prev, ok := w.target[id]; ok && prev != target {
			w.pending[id] = now
			if layerRank(target) < layerRank(prev) {
				w.downs[id]++
			}
		}
		w.target[id] = target
		if at, ok := w.pending[id]; ok && current == target {
			w.durations = append(w.durations, float64(now.Sub(at))/1e6)
			delete(w.pending, id)
		}
	}
}

func (w *switchWatch) currentLayer(room *Room, id string) string {
	room.mu.RLock()
	v := room.videos[id]
	room.mu.RUnlock()
	if v == nil {
		return "-"
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.current == nil {
		return "-"
	}
	return v.current.rid
}

func envInt(name string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v
	}
	return def
}

type pktRecord struct {
	arrival  int64
	sent     int64
	layer    byte
	pktIndex uint32
	frame    uint32
	size     int
	marker   bool
}

type subscriberProbe struct {
	id         string
	limited    bool
	joinStart  time.Time
	firstPkt   atomic.Int64 // ns
	firstKey   atomic.Int64 // ns; 1º pacote de keyframe, o primeiro quadro que o aluno consegue decodificar
	offerTook  time.Duration
	mu         sync.Mutex
	records    []pktRecord
	pc         *webrtc.PeerConnection
	connectErr error
}

func (s *subscriberProbe) add(r pktRecord) {
	s.mu.Lock()
	s.records = append(s.records, r)
	s.mu.Unlock()
}

type sendWindow struct {
	mu      sync.Mutex
	sent    map[uint32]int64 // índice do pacote → envio em ns
	frames  int
	bytes   int64
	packets int
}

// LoadResult é o resultado agregado gravado em JSON.
type LoadResult struct {
	Date                 string    `json:"date"`
	GoOS                 string    `json:"goos"`
	NumCPU               int       `json:"num_cpu"`
	Subscribers          int       `json:"subscribers"`
	Connected            int       `json:"connected"`
	WindowSeconds        float64   `json:"window_seconds"`
	TargetFPS            int       `json:"target_fps"`
	TargetMbps           float64   `json:"target_mbps"`
	PublisherSentMbps    float64   `json:"publisher_sent_mbps"`
	FPSMin               float64   `json:"fps_min"`
	FPSMean              float64   `json:"fps_mean"`
	MbpsMin              float64   `json:"mbps_min"`
	MbpsMean             float64   `json:"mbps_mean"`
	LossMaxPct           float64   `json:"loss_max_pct"`
	LossMeanPct          float64   `json:"loss_mean_pct"`
	SFUEgressMbps        float64   `json:"sfu_egress_mbps"`
	ForwardLatencyP50ms  float64   `json:"forward_latency_p50_ms"`
	ForwardLatencyP95ms  float64   `json:"forward_latency_p95_ms"`
	ForwardLatencyP99ms  float64   `json:"forward_latency_p99_ms"`
	ForwardLatencyMaxms  float64   `json:"forward_latency_max_ms"`
	JoinP50ms            float64   `json:"join_p50_ms"`
	JoinP95ms            float64   `json:"join_p95_ms"`
	JoinMaxms            float64   `json:"join_max_ms"`
	JoinKeyP50ms         float64   `json:"join_keyframe_p50_ms"`
	JoinKeyP95ms         float64   `json:"join_keyframe_p95_ms"`
	OfferP50ms           float64   `json:"sfu_offer_p50_ms"`
	OfferMaxms           float64   `json:"sfu_offer_max_ms"`
	ProcessCPUPctOfHost  float64   `json:"process_cpu_pct_of_host"`
	ProcessCPUCores      float64   `json:"process_cpu_cores"`
	HeapAllocMB          float64   `json:"heap_alloc_mb"`
	Goroutines           int       `json:"goroutines"`
	PerSubscriberFPS     []float64 `json:"per_subscriber_fps"`
	PerSubscriberLossPct []float64 `json:"per_subscriber_loss_pct"`
	// Simulcast (059/T5912): os números de FPS, taxa, perda e latência acima são dos assinantes bons, na camada de topo.
	Simulcast          bool    `json:"simulcast"`
	GoodSubscribers    int     `json:"good_subscribers"`
	GoodOnTopLayer     int     `json:"good_on_top_layer"`
	GoodDowns          int     `json:"good_downward_switches"`
	LimitedSubscribers int     `json:"limited_subscribers"`
	LimitedDown        int     `json:"limited_moved_down"`
	SwitchCount        int     `json:"switch_count"`
	SwitchP95ms        float64 `json:"switch_p95_ms"`
	SwitchMaxms        float64 `json:"switch_max_ms"`
	PLIsReceived       int64   `json:"plis_received"`
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return math.NaN()
	}
	idx := int(math.Ceil(p/100*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func waitConnected(pc *webrtc.PeerConnection, timeout time.Duration) error {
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
	return fmt.Errorf("timeout aguardando conexão (estado %s)", pc.ConnectionState())
}

func TestLoad_SFUFanout(t *testing.T) {
	subscribers := envInt("MLAB_LOADTEST_SUBSCRIBERS", 40)
	seconds := envInt("MLAB_LOADTEST_SECONDS", 20)
	fps := envInt("MLAB_LOADTEST_FPS", 30)
	mbps := float64(envInt("MLAB_LOADTEST_MBPS", 4))
	simulcast := os.Getenv("MLAB_LOADTEST_SIMULCAST") != "0"
	limitedPct := 0
	if v, err := strconv.Atoi(os.Getenv("MLAB_LOADTEST_LIMITED_PCT")); err == nil && v > 0 && v < 100 {
		limitedPct = v
	}
	lossPct := envInt("MLAB_LOADTEST_LOSS_PCT", 10)
	limitedCount := subscribers * limitedPct / 100

	if os.Getenv("MLAB_LOADTEST_SFU_LOGS") != "1" {
		log.SetOutput(io.Discard)
	}

	sfu, err := NewSFUService(Config{}) // faixa UDP padrão de produção (50000–50100)
	if err != nil {
		t.Fatalf("NewSFUService: %v", err)
	}
	defer func() { _ = sfu.RoomClosed(loadRoomID) }()

	trackReady := make(chan struct{}, 1)
	sfu.SetOnTrackReady(func(string) {
		select {
		case trackReady <- struct{}{}:
		default:
		}
	})

	// ── Publisher ────────────────────────────────────────────────────────────
	pubMedia := &webrtc.MediaEngine{}
	if err := pubMedia.RegisterDefaultCodecs(); err != nil {
		t.Fatal(err)
	}
	if err := webrtc.ConfigureSimulcastExtensionHeaders(pubMedia); err != nil {
		t.Fatal(err)
	}
	pubRegistry := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(pubMedia, pubRegistry); err != nil {
		t.Fatal(err)
	}
	pubPC, err := webrtc.NewAPI(webrtc.WithMediaEngine(pubMedia), webrtc.WithInterceptorRegistry(pubRegistry)).
		NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("publisher PC: %v", err)
	}
	defer pubPC.Close()

	layers := loadLayers(simulcast, fps, mbps)
	codec := webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000}
	var pubSender *webrtc.RTPSender
	for i, l := range layers {
		var opts []func(*webrtc.TrackLocalStaticRTP)
		if l.rid != "" {
			opts = append(opts, webrtc.WithRTPStreamID(l.rid))
		}
		l.track, err = webrtc.NewTrackLocalStaticRTP(codec, "video", "loadtest", opts...)
		if err != nil {
			t.Fatalf("track: %v", err)
		}
		l.window = &sendWindow{sent: make(map[uint32]int64, l.fps*seconds*20)}
		if i == 0 {
			if pubSender, err = pubPC.AddTrack(l.track); err != nil {
				t.Fatalf("AddTrack: %v", err)
			}
		} else if err := pubSender.AddEncoding(l.track); err != nil {
			t.Fatalf("AddEncoding: %v", err)
		}
	}
	var midID, ridID uint8
	for _, ext := range pubSender.GetParameters().HeaderExtensions {
		switch ext.URI {
		case "urn:ietf:params:rtp-hdrext:sdes:mid":
			midID = uint8(ext.ID)
		case "urn:ietf:params:rtp-hdrext:sdes:rtp-stream-id":
			ridID = uint8(ext.ID)
		}
	}

	// PLI de cada camada → keyframe só nela.
	var plisReceived atomic.Int64
	for _, l := range layers {
		go func(l *loadLayer) {
			for {
				var pkts []rtcp.Packet
				var rtcpErr error
				if l.rid != "" {
					pkts, _, rtcpErr = pubSender.ReadSimulcastRTCP(l.rid)
				} else {
					pkts, _, rtcpErr = pubSender.ReadRTCP()
				}
				if rtcpErr != nil {
					return
				}
				for _, p := range pkts {
					if _, isPLI := p.(*rtcp.PictureLossIndication); isPLI {
						plisReceived.Add(1)
						l.keyReq.Store(true)
					}
				}
			}
		}(l)
	}

	offer, err := pubPC.CreateOffer(nil)
	if err != nil {
		t.Fatalf("CreateOffer: %v", err)
	}
	gather := webrtc.GatheringCompletePromise(pubPC)
	if err := pubPC.SetLocalDescription(offer); err != nil {
		t.Fatalf("SetLocalDescription: %v", err)
	}
	<-gather
	answerSDP, err := sfu.HandlePublisherOffer(loadRoomID, loadPublisherID, pubPC.LocalDescription().SDP)
	if err != nil {
		t.Fatalf("HandlePublisherOffer: %v", err)
	}
	if err := pubPC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answerSDP}); err != nil {
		t.Fatalf("SetRemoteDescription publisher: %v", err)
	}
	if err := waitConnected(pubPC, 15*time.Second); err != nil {
		t.Fatalf("publisher não conectou ao SFU: %v", err)
	}

	// Envio de RTP sintético por camada: um quadro a cada 1/fps, bytes por quadro = taxa/8/fps.
	var recordSend atomic.Bool
	stopSend := make(chan struct{})
	var sendWG sync.WaitGroup
	for _, l := range layers {
		sendWG.Add(1)
		go func(l *loadLayer) {
			defer sendWG.Done()
			frameBytes := int(l.mbps * 1_000_000 / 8 / float64(l.fps))
			ticker := time.NewTicker(time.Second / time.Duration(l.fps))
			defer ticker.Stop()
			var seq uint16
			var pktIndex, frame uint32
			ts := uint32(0)
			buf := make([]byte, rtpPayloadMax)
			for {
				select {
				case <-stopSend:
					return
				case <-ticker.C:
				}
				key := frame == 0 || l.keyReq.Swap(false)
				remaining := frameBytes
				first := true
				for remaining > 0 {
					n := rtpPayloadMax
					if remaining < n {
						n = remaining
					}
					if n < payloadHeaderLen {
						n = payloadHeaderLen
					}
					remaining -= n
					buf[0], buf[1] = 0x00, 0x01
					if first {
						buf[0] = 0x10 // VP8: S=1, PID=0 (início do quadro)
						if key {
							buf[1] = 0x00 // bit P = 0: keyframe
						}
					}
					buf[2] = l.id
					now := time.Now().UnixNano()
					binary.BigEndian.PutUint64(buf[3:11], uint64(now))
					binary.BigEndian.PutUint32(buf[11:15], pktIndex)
					binary.BigEndian.PutUint32(buf[15:19], frame)
					pkt := &rtp.Packet{
						Header: rtp.Header{
							Version:        2,
							PayloadType:    96,
							SequenceNumber: seq,
							Timestamp:      ts,
							Marker:         remaining <= 0,
						},
						Payload: buf[:n],
					}
					if l.rid != "" {
						_ = pkt.Header.SetExtension(midID, []byte("0"))
						_ = pkt.Header.SetExtension(ridID, []byte(l.rid))
					}
					if err := l.track.WriteRTP(pkt); err == nil && recordSend.Load() {
						l.window.mu.Lock()
						l.window.sent[pktIndex] = now
						l.window.packets++
						l.window.bytes += int64(n + 12)
						if pkt.Marker {
							l.window.frames++
						}
						l.window.mu.Unlock()
					}
					seq++
					pktIndex++
					first = false
				}
				frame++
				ts += 90000 / uint32(l.fps)
			}
		}(l)
	}
	stopSending := func() {
		select {
		case <-stopSend:
		default:
			close(stopSend)
		}
		sendWG.Wait()
	}
	defer stopSending()

	select {
	case <-trackReady:
	case <-time.After(15 * time.Second):
		t.Fatal("SFU não sinalizou a track do publisher")
	}
	room, _ := sfu.getRoom(loadRoomID)
	if simulcast {
		deadline := time.Now().Add(15 * time.Second)
		for len(layerRIDs(room)) < len(layers) && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
	}

	// Acompanha as trocas de camada a cada 20 ms.
	watch := &switchWatch{target: map[string]string{}, pending: map[string]time.Time{}, downs: map[string]int{}}
	stopWatch := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopWatch:
				return
			case <-ticker.C:
				watch.poll(room)
			}
		}
	}()
	defer func() {
		select {
		case <-stopWatch:
		default:
			close(stopWatch)
		}
		<-watchDone
	}()

	var lossyAPI *webrtc.API
	if limitedCount > 0 {
		if lossyAPI, err = newLossyAPI(lossPct); err != nil {
			t.Fatal(err)
		}
	}

	// ── Assinantes ───────────────────────────────────────────────────────────
	probes := make([]*subscriberProbe, subscribers)
	var wg sync.WaitGroup
	for i := 0; i < subscribers; i++ {
		p := &subscriberProbe{id: fmt.Sprintf("aluno-%02d", i+1), limited: i < limitedCount, records: make([]pktRecord, 0, fps*seconds*16)}
		probes[i] = p
		wg.Add(1)
		go func(p *subscriberProbe) {
			defer wg.Done()
			p.joinStart = time.Now()
			offerSDP, err := sfu.CreateSubscriberOffer(loadRoomID, p.id, loadPublisherID)
			p.offerTook = time.Since(p.joinStart)
			if err != nil {
				p.connectErr = fmt.Errorf("CreateSubscriberOffer: %w", err)
				return
			}
			var pc *webrtc.PeerConnection
			if p.limited {
				pc, err = lossyAPI.NewPeerConnection(webrtc.Configuration{})
			} else {
				pc, err = webrtc.NewPeerConnection(webrtc.Configuration{})
			}
			if err != nil {
				p.connectErr = err
				return
			}
			p.pc = pc
			pc.OnTrack(func(tr *webrtc.TrackRemote, rcv *webrtc.RTPReceiver) {
				go func() {
					for {
						if _, _, e := rcv.ReadRTCP(); e != nil {
							return
						}
					}
				}()
				for {
					pkt, _, e := tr.ReadRTP()
					if e != nil {
						return
					}
					arrival := time.Now().UnixNano()
					if len(pkt.Payload) < payloadHeaderLen {
						continue
					}
					p.firstPkt.CompareAndSwap(0, arrival)
					if pkt.Payload[0]&0x10 != 0 && pkt.Payload[1] == 0x00 {
						p.firstKey.CompareAndSwap(0, arrival)
					}
					p.add(pktRecord{
						arrival:  arrival,
						layer:    pkt.Payload[2],
						sent:     int64(binary.BigEndian.Uint64(pkt.Payload[3:11])),
						pktIndex: binary.BigEndian.Uint32(pkt.Payload[11:15]),
						frame:    binary.BigEndian.Uint32(pkt.Payload[15:19]),
						size:     len(pkt.Payload) + 12,
						marker:   pkt.Marker,
					})
				}
			})
			if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offerSDP}); err != nil {
				p.connectErr = fmt.Errorf("SetRemoteDescription: %w", err)
				return
			}
			answer, err := pc.CreateAnswer(nil)
			if err != nil {
				p.connectErr = fmt.Errorf("CreateAnswer: %w", err)
				return
			}
			g := webrtc.GatheringCompletePromise(pc)
			if err := pc.SetLocalDescription(answer); err != nil {
				p.connectErr = fmt.Errorf("SetLocalDescription: %w", err)
				return
			}
			<-g
			if err := sfu.HandleSubscriberAnswer(loadRoomID, p.id, pc.LocalDescription().SDP); err != nil {
				p.connectErr = fmt.Errorf("HandleSubscriberAnswer: %w", err)
			}
		}(p)
	}
	wg.Wait()
	defer func() {
		for _, p := range probes {
			if p.pc != nil {
				_ = p.pc.Close()
			}
		}
	}()

	// Espera o primeiro pacote em todos e, em simulcast, os assinantes bons na camada f (entram em h e sobem em ~6 s).
	topLayer := "f"
	if !simulcast {
		topLayer = ""
	}
	settleDeadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(settleDeadline) {
		all := true
		for _, p := range probes {
			if p.connectErr != nil {
				continue
			}
			if p.firstPkt.Load() == 0 || (!p.limited && watch.currentLayer(room, p.id) != topLayer) {
				all = false
				break
			}
		}
		if all {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	// ── Janela de medição ────────────────────────────────────────────────────
	time.Sleep(2 * time.Second) // aquecimento
	cpuStart := processCPUTime()
	recordSend.Store(true)
	winStart := time.Now()
	time.Sleep(time.Duration(seconds) * time.Second)
	recordSend.Store(false)
	winEnd := time.Now()
	cpuEnd := processCPUTime()
	time.Sleep(500 * time.Millisecond) // pacotes em trânsito / retransmissões tardias
	stopSending()

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	window := winEnd.Sub(winStart).Seconds()
	top := layers[len(layers)-1]
	sent := map[byte]map[uint32]int64{}
	var sentBytes int64
	var sentFrames int
	for _, l := range layers {
		l.window.mu.Lock()
		sent[l.id] = l.window.sent
		sentBytes += l.window.bytes
		if l == top {
			sentFrames = l.window.frames
		}
		l.window.mu.Unlock()
	}
	topSent := sent[top.id]

	res := LoadResult{
		Date:               time.Now().Format(time.RFC3339),
		GoOS:               runtime.GOOS,
		NumCPU:             runtime.NumCPU(),
		Subscribers:        subscribers,
		WindowSeconds:      window,
		TargetFPS:          fps,
		TargetMbps:         mbps,
		PublisherSentMbps:  float64(sentBytes) * 8 / window / 1e6,
		HeapAllocMB:        float64(mem.HeapAlloc) / (1 << 20),
		Goroutines:         runtime.NumGoroutine(),
		Simulcast:          simulcast,
		LimitedSubscribers: limitedCount,
		PLIsReceived:       plisReceived.Load(),
	}
	cpu := (cpuEnd - cpuStart).Seconds()
	res.ProcessCPUCores = cpu / window
	res.ProcessCPUPctOfHost = 100 * res.ProcessCPUCores / float64(runtime.NumCPU())

	var latencies, joins, keyJoins, offers []float64
	var fpsSum, mbpsSum, lossSum, egressBytes float64
	res.FPSMin, res.MbpsMin = math.Inf(1), math.Inf(1)
	for _, p := range probes {
		if p.connectErr != nil {
			t.Errorf("%s: falha ao conectar: %v", p.id, p.connectErr)
			continue
		}
		first := p.firstPkt.Load()
		if first == 0 {
			t.Errorf("%s: nenhum pacote recebido", p.id)
			continue
		}
		res.Connected++
		joins = append(joins, float64(first-p.joinStart.UnixNano())/1e6)
		if key := p.firstKey.Load(); key != 0 {
			keyJoins = append(keyJoins, float64(key-p.joinStart.UnixNano())/1e6)
		}
		offers = append(offers, float64(p.offerTook)/1e6)

		p.mu.Lock()
		recs := p.records
		p.mu.Unlock()
		layerNow := watch.currentLayer(room, p.id)
		if p.limited {
			if layerRank(layerNow) < layerRank("h") {
				res.LimitedDown++
			}
			for _, r := range recs {
				if _, inWin := sent[r.layer][r.pktIndex]; inWin {
					egressBytes += float64(r.size)
				}
			}
			continue
		}
		res.GoodSubscribers++
		if layerNow == topLayer {
			res.GoodOnTopLayer++
		}

		unique := make(map[uint32]struct{}, len(topSent))
		frames := make(map[uint32]struct{})
		var bytes int
		for _, r := range recs {
			if r.layer != top.id {
				continue
			}
			if _, inWin := topSent[r.pktIndex]; !inWin {
				continue
			}
			if _, dup := unique[r.pktIndex]; dup {
				continue
			}
			unique[r.pktIndex] = struct{}{}
			bytes += r.size
			if r.marker {
				frames[r.frame] = struct{}{}
			}
			latencies = append(latencies, float64(r.arrival-r.sent)/1e6)
		}
		subFPS := float64(len(frames)) / window
		subMbps := float64(bytes) * 8 / window / 1e6
		lossPct := 0.0
		if len(topSent) > 0 {
			lossPct = 100 * float64(len(topSent)-len(unique)) / float64(len(topSent))
		}
		res.PerSubscriberFPS = append(res.PerSubscriberFPS, math.Round(subFPS*10)/10)
		res.PerSubscriberLossPct = append(res.PerSubscriberLossPct, math.Round(lossPct*1000)/1000)
		fpsSum += subFPS
		mbpsSum += subMbps
		lossSum += lossPct
		egressBytes += float64(bytes)
		res.FPSMin = math.Min(res.FPSMin, subFPS)
		res.MbpsMin = math.Min(res.MbpsMin, subMbps)
		res.LossMaxPct = math.Max(res.LossMaxPct, lossPct)
	}
	if res.GoodSubscribers > 0 {
		n := float64(res.GoodSubscribers)
		res.FPSMean = fpsSum / n
		res.MbpsMean = mbpsSum / n
		res.LossMeanPct = lossSum / n
	}
	res.SFUEgressMbps = egressBytes * 8 / window / 1e6
	sort.Float64s(latencies)
	sort.Float64s(joins)
	res.ForwardLatencyP50ms = percentile(latencies, 50)
	res.ForwardLatencyP95ms = percentile(latencies, 95)
	res.ForwardLatencyP99ms = percentile(latencies, 99)
	if len(latencies) > 0 {
		res.ForwardLatencyMaxms = latencies[len(latencies)-1]
	}
	sort.Float64s(offers)
	res.OfferP50ms = percentile(offers, 50)
	if len(offers) > 0 {
		res.OfferMaxms = offers[len(offers)-1]
	}
	res.JoinP50ms = percentile(joins, 50)
	res.JoinP95ms = percentile(joins, 95)
	sort.Float64s(keyJoins)
	if len(keyJoins) > 0 {
		res.JoinKeyP50ms = percentile(keyJoins, 50)
		res.JoinKeyP95ms = percentile(keyJoins, 95)
	}
	if len(joins) > 0 {
		res.JoinMaxms = joins[len(joins)-1]
	}

	watch.mu.Lock()
	switches := append([]float64(nil), watch.durations...)
	for _, p := range probes {
		if !p.limited {
			res.GoodDowns += watch.downs[p.id]
		}
	}
	watch.mu.Unlock()
	sort.Float64s(switches)
	res.SwitchCount = len(switches)
	if len(switches) > 0 {
		res.SwitchP95ms = percentile(switches, 95)
		res.SwitchMaxms = switches[len(switches)-1]
	}

	t.Logf("Ambiente: %s, %d CPUs lógicas; janela de %.1fs; simulcast %v; quadros da camada de topo na janela: %d; PLIs recebidos pelo publisher: %d",
		res.GoOS, res.NumCPU, window, simulcast, sentFrames, res.PLIsReceived)
	t.Logf("Assinantes conectados: %d/%d (bons %d, com perda simulada de %d%%: %d)", res.Connected, res.Subscribers, res.GoodSubscribers, lossPct, res.LimitedSubscribers)
	t.Logf("Bons na camada de topo: %d/%d; descidas dos bons: %d; com perda que desceram: %d/%d",
		res.GoodOnTopLayer, res.GoodSubscribers, res.GoodDowns, res.LimitedDown, res.LimitedSubscribers)
	t.Logf("Trocas de camada: %d; da decisão à camada nova: p95 %.0f, máx %.0f ms", res.SwitchCount, res.SwitchP95ms, res.SwitchMaxms)
	t.Logf("FPS recebido (bons, camada de topo): mín %.1f, média %.1f (alvo %d)", res.FPSMin, res.FPSMean, fps)
	t.Logf("Bitrate recebido por assinante bom: mín %.2f, média %.2f Mbps (alvo %.1f)", res.MbpsMin, res.MbpsMean, mbps)
	t.Logf("Perda pós-NACK (bons): máx %.3f%%, média %.3f%%", res.LossMaxPct, res.LossMeanPct)
	t.Logf("Upload do publisher: %.2f Mbps (uma única upstream, %d camada(s)); saída total do SFU: %.1f Mbps",
		res.PublisherSentMbps, len(layers), res.SFUEgressMbps)
	t.Logf("Latência de encaminhamento (publisher→SFU→assinante bom, loopback): p50 %.2f, p95 %.2f, p99 %.2f, máx %.2f ms",
		res.ForwardLatencyP50ms, res.ForwardLatencyP95ms, res.ForwardLatencyP99ms, res.ForwardLatencyMaxms)
	t.Logf("Tempo de entrada (pedido de oferta→1º pacote, entradas simultâneas): p50 %.0f, p95 %.0f, máx %.0f ms", res.JoinP50ms, res.JoinP95ms, res.JoinMaxms)
	t.Logf("Tempo até o 1º keyframe (primeiro quadro decodificável): p50 %.0f, p95 %.0f ms", res.JoinKeyP50ms, res.JoinKeyP95ms)
	t.Logf("Duração de CreateSubscriberOffer no SFU: p50 %.0f, máx %.0f ms", res.OfferP50ms, res.OfferMaxms)
	t.Logf("CPU do processo (SFU + publisher + %d assinantes): %.2f núcleos = %.1f%% do host; heap %.1f MB; goroutines %d",
		res.Connected, res.ProcessCPUCores, res.ProcessCPUPctOfHost, res.HeapAllocMB, res.Goroutines)

	if out := os.Getenv("MLAB_LOADTEST_OUT"); out != "" {
		if data, err := json.MarshalIndent(res, "", "  "); err != nil {
			t.Errorf("falha ao serializar o resultado: %v", err)
		} else if err := os.WriteFile(out, data, 0o644); err != nil {
			t.Errorf("falha ao gravar %s: %v", out, err)
		}
	}

	// Critérios: todos recebem; os bons ficam na camada de topo com FPS de RNF-5901 e perda < 2%; os com perda
	// descem sem derrubar os bons (RN-5901); cada troca termina em até 2 s depois da decisão (RNF-5903).
	minFPS := 29.0
	if fps == 60 {
		minFPS = 58
	}
	if res.Connected != subscribers {
		t.Errorf("esperado %d assinantes recebendo mídia, obtido %d", subscribers, res.Connected)
	}
	if res.GoodSubscribers > 0 && res.FPSMin < minFPS {
		t.Errorf("FPS mínimo dos bons %.1f abaixo de %.0f", res.FPSMin, minFPS)
	}
	if res.LossMaxPct >= 2 {
		t.Errorf("perda máxima dos bons %.3f%% não está abaixo de 2%%", res.LossMaxPct)
	}
	if res.GoodOnTopLayer != res.GoodSubscribers || res.GoodDowns != 0 {
		t.Errorf("os bons deveriam ficar na camada de topo: %d/%d nela, %d descida(s)", res.GoodOnTopLayer, res.GoodSubscribers, res.GoodDowns)
	}
	if simulcast && res.LimitedDown != res.LimitedSubscribers {
		t.Errorf("os assinantes com perda deveriam descer de camada: %d/%d desceram", res.LimitedDown, res.LimitedSubscribers)
	}
	if res.SwitchMaxms > 2000 {
		t.Errorf("troca de camada levou %.0f ms (máximo 2000, RNF-5903)", res.SwitchMaxms)
	}
}
