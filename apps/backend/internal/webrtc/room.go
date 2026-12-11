package webrtc

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v3"
)

// ErrMediaNotReady indica que a track de vídeo do professor ainda não existe na SFU. O aluno volta a assinar
// quando receber stream-started (023/RF-2302).
var ErrMediaNotReady = errors.New("midia do professor ainda nao esta pronta")

var videoMLineRe = regexp.MustCompile(`(m=video [^\r\n]+)\r\n`)

// withVideoBandwidth insere as linhas de banda b=AS/b=TIAS logo após a linha m=video da oferta.
func withVideoBandwidth(sdp string) string {
	return videoMLineRe.ReplaceAllString(sdp, "$1\r\nb=AS:6000\r\nb=TIAS:6000000\r\n")
}

// publisherLayer é uma camada de vídeo do professor recebida pela SFU (059/RF-5911): "q", "h", "f", ou "" quando o
// professor publica sem simulcast, tratada como a camada de topo.
type publisherLayer struct {
	rid      string
	ssrc     uint32
	mimeType string
	// stale marca a camada de uma publicação substituída: os pacotes dela que ainda chegarem são descartados.
	stale atomic.Bool

	// Limitador de PLI da camada (059/C-5906), sob r.mu.
	lastPLI    time.Time
	pendingPLI bool

	// Medição da camada para a escolha de camada (059/C-5903): bytes e quadros recebidos e o último pacote (ns).
	bytes      atomic.Uint64
	frames     atomic.Uint64
	lastPacket atomic.Int64
}

// Room gerencia as PeerConnections do publisher (professor) e subscribers (alunos) de uma sala.
type Room struct {
	id  string
	api *webrtc.API
	mu  sync.RWMutex

	publisherID string
	publisherPC *webrtc.PeerConnection

	// videoCodec é o codec do vídeo do professor, definido quando a primeira camada chega; cada aluno recebe uma
	// track própria com ele (059/RF-5911). O áudio continua numa track só, repassada a todos.
	videoCodec *webrtc.RTPCodecCapability
	audioTrack *webrtc.TrackLocalStaticRTP

	// layers são as camadas de vídeo da publicação atual, por RID (059/RF-5911), sob r.mu.
	layers map[string]*publisherLayer

	subscribers map[string]*webrtc.PeerConnection
	// estimators é o estimador de banda (GCC) da conexão de cada aluno (059/RF-5912), sob r.mu.
	estimators map[string]cc.BandwidthEstimator
	// newSubscriberPC cria a conexão de um aluno com o estimador dela; nil = r.api, sem estimador.
	newSubscriberPC func() (*webrtc.PeerConnection, cc.BandwidthEstimator, error)
	// videos é o encaminhador de vídeo de cada aluno, sob r.mu; fanout é a cópia lida pelos laços das camadas a cada
	// pacote, sem disputar r.mu (059/RF-5911).
	videos map[string]*subscriberVideo
	fanout atomic.Pointer[[]*subscriberVideo]
	// layerReason é o motivo da última troca de camada de cada aluno (059/RF-5914), sob r.mu.
	layerReason map[string]string

	// trackGen muda sempre que uma track local é criada. subscriberGen guarda a geração usada na oferta de cada
	// aluno, para que uma oferta pendente só seja reaproveitada com o mesmo conjunto de tracks (023/RF-2303).
	trackGen      uint64
	subscriberGen map[string]uint64

	onTrackReady func(roomID string)
	closeCh      chan struct{}

	// Vigia do vídeo do professor (059/RF-5905), sob r.mu. publisherGen muda a cada oferta do professor, para que um
	// temporizador de uma publicação antiga não dispare na nova.
	onVideoMissing func(roomID string)
	publisherGen   uint64
	videoArrived   bool
	videoWatch     *time.Timer

	// pliWriter substitui o envio do PLI ao professor nos testes do limitador; nil = PeerConnection do professor.
	pliWriter func(ssrc uint32)

	// Fechamento da mídia de aluno abandonada (059/C-5911), sob r.mu: mediaDown arma quando a conexão fica
	// disconnected/failed; signalingGone arma quando o aluno sai da sinalização. Cada temporizador guarda a conexão
	// que capturou, para nunca agir sobre uma conexão mais nova do mesmo aluno (#193).
	mediaDown     map[string]pcTimer
	signalingGone map[string]pcTimer

	// Métricas por aluno para o painel de diagnóstico (058/RF-5815), sob statsMu para não disputar r.mu.
	statsMu  sync.Mutex
	receiver map[string]receiverSample
	sent     map[string]bytesSample
	quality  map[string]qualitySample
}

func newRoom(id string, api *webrtc.API, onTrackReady func(roomID string)) *Room {
	r := &Room{
		id:            id,
		api:           api,
		layers:        make(map[string]*publisherLayer),
		subscribers:   make(map[string]*webrtc.PeerConnection),
		estimators:    make(map[string]cc.BandwidthEstimator),
		videos:        make(map[string]*subscriberVideo),
		layerReason:   make(map[string]string),
		subscriberGen: make(map[string]uint64),
		onTrackReady:  onTrackReady,
		closeCh:       make(chan struct{}),
		receiver:      make(map[string]receiverSample),
		sent:          make(map[string]bytesSample),
		quality:       make(map[string]qualitySample),
		mediaDown:     make(map[string]pcTimer),
		signalingGone: make(map[string]pcTimer),
	}
	go r.runLayerPolicy()
	return r
}

func (r *Room) handlePublisherOffer(publisherID, sdp string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.publisherPC != nil {
		_ = r.publisherPC.Close()
	}

	r.publisherID = publisherID
	r.publisherGen++
	gen := r.publisherGen
	r.videoArrived = false
	r.stopVideoWatchLocked()
	r.resetLayersLocked()

	pc, err := r.api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return "", fmt.Errorf("falha ao criar PeerConnection do publisher: %w", err)
	}

	r.publisherPC = pc

	// Estado da mídia do professor no log, como já se faz com a dos alunos (059/RF-5902).
	pc.OnICEConnectionStateChange(func(state webrtc.ICEConnectionState) {
		log.Printf("[SFU] Publisher %s mudou iceConnectionState para: %s", publisherID, state.String())
	})
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		log.Printf("[SFU] Publisher %s mudou connectionState para: %s", publisherID, state.String())
		if state == webrtc.PeerConnectionStateConnected {
			r.armVideoWatch(gen)
		}
	})

	// Trata o recebimento das tracks de vídeo e áudio do professor
	pc.OnTrack(func(remoteTrack *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		kind := remoteTrack.Kind()
		firstCodec := remoteTrack.Codec()
		rid := remoteTrack.RID()
		log.Printf("[SFU] Nova track recebida do professor (%s): Kind=%s, MimeType=%s, SSRC=%d, RID=%q", publisherID, kind.String(), firstCodec.MimeType, remoteTrack.SSRC(), rid)

		// O codec da track local é sempre do mesmo tipo da track remota (059/RF-5904).
		var negotiated []webrtc.RTPCodecParameters
		if receiver != nil {
			negotiated = receiver.GetParameters().Codecs
		}
		codec, ok := resolveTrackCodec(kind, firstCodec, negotiated)
		if !ok {
			log.Printf("[SFU] Track %s do professor sem codec negociado do mesmo tipo (chegou %s): ignorada", kind.String(), firstCodec.MimeType)
			return
		}
		if codec.MimeType != firstCodec.MimeType {
			log.Printf("[SFU] Track %s do professor chegou com codec %s; usando %s", kind.String(), firstCodec.MimeType, codec.MimeType)
		}
		allowedPT := payloadTypesOfKind(kind, negotiated)

		if kind != webrtc.RTPCodecTypeVideo && kind != webrtc.RTPCodecTypeAudio {
			return
		}
		audioTrack, notifyReady, err := r.ensureLocalTrack(kind, codec.RTPCodecCapability)
		if err != nil {
			log.Printf("[SFU] Erro ao criar TrackLocalStaticRTP (%s): %v", kind.String(), err)
			return
		}

		// Camada de vídeo desta publicação (059/RF-5911). Só a primeira camada sinaliza prontidão, para que os alunos
		// não assinem de novo a cada camada que chega.
		var layer *publisherLayer
		if kind == webrtc.RTPCodecTypeVideo {
			layer = &publisherLayer{rid: rid, ssrc: uint32(remoteTrack.SSRC()), mimeType: codec.MimeType}
			r.mu.Lock()
			current := r.publisherGen == gen
			firstLayer := false
			if current {
				firstLayer = len(r.layers) == 0
				r.layers[rid] = layer
				r.videoArrived = true
				r.stopVideoWatchLocked()
				r.retargetLocked()
			} else {
				layer.stale.Store(true)
			}
			r.mu.Unlock()
			notifyReady = notifyReady && firstLayer
			if current {
				r.requestLayerKeyFrame(layer)
				time.AfterFunc(300*time.Millisecond, func() { r.requestLayerKeyFrame(layer) })
			}
		}

		// Notifica que a mídia está pronta na SFU: no vídeo, e de novo no áudio que chega depois dele (023/RF-2304)
		if notifyReady {
			r.mu.RLock()
			readyCb := r.onTrackReady
			r.mu.RUnlock()
			if readyCb != nil {
				go readyCb(r.id)
			}
		}

		// Repasse de pacotes RTP em memória (Zero gravação em disco, RNF-15 / RNF-16)
		// No simulcast cada camada tem o seu RTCP: Read leria a primeira camada, que pode nem ter chegado (059/T5906).
		if receiver != nil {
			go func() {
				rtcpBuf := make([]byte, 1500)
				for {
					var rtcpErr error
					if rid != "" {
						_, _, rtcpErr = receiver.ReadSimulcast(rtcpBuf, rid)
					} else {
						_, _, rtcpErr = receiver.Read(rtcpBuf)
					}
					if rtcpErr != nil {
						return
					}
				}
			}()
		}
		buf := make([]byte, 16384)
		var pkt rtp.Packet
		dropped, lastDropLog := 0, time.Time{}
		for {
			n, _, err := remoteTrack.Read(buf)
			if err != nil {
				if err != io.EOF {
					log.Printf("[SFU] Erro de leitura RTP da track %s: %v", remoteTrack.ID(), err)
				}
				break
			}

			// Pacote com payload type de outro tipo de mídia não vai para a track dos alunos (059/RF-5904).
			if pt, ok := payloadTypeOf(buf[:n]); ok && len(allowedPT) > 0 && !allowedPT[pt] {
				dropped++
				if now := time.Now(); now.Sub(lastDropLog) >= 10*time.Second {
					log.Printf("[SFU] %d pacote(s) da track %s do professor com payload type de outro tipo descartados (último: %d)", dropped, kind.String(), pt)
					dropped, lastDropLog = 0, now
				}
				continue
			}

			if layer == nil {
				if _, err := audioTrack.Write(buf[:n]); err != nil && err != io.ErrClosedPipe {
					// Pipe fechado quando nao ha subscribers ou track encerrada
				}
				continue
			}

			// Vídeo: cada aluno recebe o pacote se ele for da camada dele (059/RF-5911).
			if layer.stale.Load() {
				continue
			}
			if err := pkt.Unmarshal(buf[:n]); err != nil {
				continue
			}
			stripHeaderExtensions(&pkt)
			keyStart := isKeyFrameStart(layer.mimeType, pkt.Payload)
			now := time.Now()
			layer.bytes.Add(uint64(n))
			if pkt.Marker {
				layer.frames.Add(1)
			}
			layer.lastPacket.Store(now.UnixNano())
			if videos := r.fanout.Load(); videos != nil {
				for _, v := range *videos {
					v.writeFrom(layer, &pkt, keyStart, now)
				}
			}
		}
	})

	offer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  sdp,
	}

	if err := pc.SetRemoteDescription(offer); err != nil {
		return "", fmt.Errorf("falha ao aplicar RemoteDescription do publisher: %w", err)
	}

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return "", fmt.Errorf("falha ao criar Answer do publisher: %w", err)
	}

	gatherComplete := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		return "", fmt.Errorf("falha ao aplicar LocalDescription do publisher: %w", err)
	}
	<-gatherComplete

	return pc.LocalDescription().SDP, nil
}

// ensureLocalTrack prepara a mídia do tipo pedido na primeira vez (e muda trackGen). No vídeo, guarda o codec que as
// tracks dos alunos vão usar e não devolve track; no áudio, devolve a track compartilhada. notifyReady indica se a
// sala deve sinalizar prontidão: sempre no vídeo; no áudio, só quando ele é criado depois do vídeo, para que quem
// assinou no intervalo receba uma oferta nova com áudio (023/RF-2304).
func (r *Room) ensureLocalTrack(kind webrtc.RTPCodecType, codec webrtc.RTPCodecCapability) (audioTrack *webrtc.TrackLocalStaticRTP, notifyReady bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	switch kind {
	case webrtc.RTPCodecTypeVideo:
		if r.videoCodec == nil {
			c := codec
			r.videoCodec = &c
			r.trackGen++
		}
		return nil, true, nil
	case webrtc.RTPCodecTypeAudio:
		if r.audioTrack == nil {
			track, err := webrtc.NewTrackLocalStaticRTP(codec, "audio", "mlab-stream")
			if err != nil {
				return nil, false, err
			}
			r.audioTrack = track
			r.trackGen++
			return r.audioTrack, r.videoCodec != nil, nil
		}
		return r.audioTrack, false, nil
	}
	return nil, false, nil
}

// resetLayersLocked descarta as camadas da publicação anterior. Os alunos continuam com as suas tracks e trocam para
// a camada nova no primeiro keyframe dela, sem salto de sequência. Exige r.mu.
func (r *Room) resetLayersLocked() {
	for _, layer := range r.layers {
		layer.stale.Store(true)
	}
	r.layers = make(map[string]*publisherLayer)
}

// retargetLocked recalcula a camada de destino de cada aluno entre as que estão chegando e pede keyframe à camada
// nova de quem mudou. Exige r.mu.
func (r *Room) retargetLocked() {
	for _, v := range r.videos {
		if rid, changed := v.retarget(r.layers); changed {
			if layer := r.layers[rid]; layer != nil {
				r.requestLayerKeyFrameLocked(layer)
			}
		}
	}
}

// rebuildFanoutLocked refaz a cópia dos encaminhadores lida pelos laços das camadas. Exige r.mu.
func (r *Room) rebuildFanoutLocked() {
	videos := make([]*subscriberVideo, 0, len(r.videos))
	for _, v := range r.videos {
		videos = append(videos, v)
	}
	r.fanout.Store(&videos)
}

func (r *Room) createSubscriberOffer(subscriberID, publisherID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Sem a track de vídeo do professor não há o que assinar: a oferta sairia vazia e o aluno ficaria com tela
	// preta. O hub responde "waiting" e o stream-started dispara a nova assinatura (023/RF-2302).
	if r.videoCodec == nil {
		return "", ErrMediaNotReady
	}

	// Oferta pendente só é reaproveitada (subscribe-request duplicado) se foi criada com as mesmas tracks de agora;
	// senão a PeerConnection antiga é descartada e uma oferta nova sai com as tracks atuais (023/RF-2303).
	if existingPC, exists := r.subscribers[subscriberID]; exists {
		if existingPC.SignalingState() == webrtc.SignalingStateHaveLocalOffer &&
			existingPC.LocalDescription() != nil &&
			r.subscriberGen[subscriberID] == r.trackGen {
			return withVideoBandwidth(existingPC.LocalDescription().SDP), nil
		}
		r.removeSubscriberLocked(subscriberID)
		_ = existingPC.Close()
	}

	pc, estimator, err := r.createSubscriberPC()
	if err != nil {
		return "", fmt.Errorf("falha ao criar PeerConnection do subscriber %s: %w", subscriberID, err)
	}

	r.subscribers[subscriberID] = pc
	if estimator != nil {
		r.estimators[subscriberID] = estimator
	}
	r.subscriberGen[subscriberID] = r.trackGen

	// Um keyframe por conexão de aluno, na primeira vez que ela fica connected (059/RF-5908). Uma volta de
	// disconnected para connected não pede: se o aluno perdeu imagem, o navegador dele manda PLI.
	var connectedOnce sync.Once
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		log.Printf("[SFU] Subscriber %s mudou connectionState para: %s", subscriberID, state.String())
		switch state {
		case webrtc.PeerConnectionStateConnected:
			r.cancelMediaDown(subscriberID, pc)
			connectedOnce.Do(func() { r.requestSubscriberKeyFrame(subscriberID) })
		case webrtc.PeerConnectionStateDisconnected, webrtc.PeerConnectionStateFailed:
			r.armMediaDown(subscriberID, pc)
		}
	})

	pc.OnICEConnectionStateChange(func(state webrtc.ICEConnectionState) {
		log.Printf("[SFU] Subscriber %s mudou iceConnectionState para: %s", subscriberID, state.String())
	})

	// Track de vídeo própria do aluno, alimentada pela camada dele (059/RF-5911); o SDP do aluno não muda.
	videoTrack, err := webrtc.NewTrackLocalStaticRTP(*r.videoCodec, "video", "mlab-stream")
	if err != nil {
		r.removeSubscriberLocked(subscriberID)
		_ = pc.Close()
		return "", fmt.Errorf("falha ao criar a track de video do subscriber %s: %w", subscriberID, err)
	}
	video := newSubscriberVideo(videoTrack, r.videoCodec.ClockRate)
	r.videos[subscriberID] = video
	video.retarget(r.layers)
	r.rebuildFanoutLocked()

	if sender, err := pc.AddTrack(videoTrack); err != nil {
		log.Printf("[SFU] Erro ao adicionar videoTrack para %s: %v", subscriberID, err)
	} else {
		go func() {
			rtcpBuf := make([]byte, 1500)
			for {
				n, _, rtcpErr := sender.Read(rtcpBuf)
				if rtcpErr != nil {
					return
				}
				packets, err := rtcp.Unmarshal(rtcpBuf[:n])
				if err != nil {
					continue
				}
				for _, pkt := range packets {
					switch p := pkt.(type) {
					case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
						r.requestSubscriberKeyFrame(subscriberID)
					case *rtcp.ReceiverReport:
						r.recordReceiverReport(subscriberID, p)
					}
				}
			}
		}()
	}

	if r.audioTrack != nil {
		sender, err := pc.AddTrack(r.audioTrack)
		if err != nil {
			log.Printf("[SFU] Erro ao adicionar audioTrack para %s: %v", subscriberID, err)
		} else {
			go func() {
				rtcpBuf := make([]byte, 1500)
				for {
					if _, _, rtcpErr := sender.Read(rtcpBuf); rtcpErr != nil {
						return
					}
				}
			}()
		}
	}

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return "", fmt.Errorf("falha ao criar Offer do subscriber %s: %w", subscriberID, err)
	}

	gatherComplete := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		return "", fmt.Errorf("falha ao aplicar LocalDescription do subscriber %s: %w", subscriberID, err)
	}
	<-gatherComplete

	return withVideoBandwidth(pc.LocalDescription().SDP), nil
}

// createSubscriberPC cria a conexão de um aluno com o estimador de banda dela (059/T5906).
func (r *Room) createSubscriberPC() (*webrtc.PeerConnection, cc.BandwidthEstimator, error) {
	if r.newSubscriberPC != nil {
		return r.newSubscriberPC()
	}
	pc, err := r.api.NewPeerConnection(webrtc.Configuration{})
	return pc, nil, err
}

func (r *Room) handleSubscriberAnswer(subscriberID, sdp string) error {
	r.mu.RLock()
	pc, exists := r.subscribers[subscriberID]
	r.mu.RUnlock()

	if !exists {
		return fmt.Errorf("subscriber nao encontrado: %s", subscriberID)
	}

	// Se o PeerConnection já concluiu a negociação e está em stable, ignora respostas redundantes sem erro
	if pc.SignalingState() == webrtc.SignalingStateStable {
		log.Printf("[SFU] Subscriber %s já está em estado stable, ignorando answer redundante", subscriberID)
		return nil
	}

	// Se o SDP não contiver parâmetros de transporte ICE (ex: resposta vazia ou prematura antes de mídia ativa), ignora sem erro
	if !strings.Contains(sdp, "ice-ufrag") {
		log.Printf("[SFU] Resposta do subscriber %s ignorada por ausência de credenciais ICE (stream ainda não pronta)", subscriberID)
		return nil
	}

	answer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  sdp,
	}

	if err := pc.SetRemoteDescription(answer); err != nil {
		return fmt.Errorf("falha ao aplicar RemoteDescription do subscriber %s: %w", subscriberID, err)
	}

	return nil
}

// ErrNoSubscriberPC indica que o aluno não tem conexão de mídia para reiniciar (059/RF-5907).
var ErrNoSubscriberPC = errors.New("aluno sem conexao de midia")

// restartSubscriberICE gera, na conexão de mídia existente do aluno, uma oferta com ICE restart, sem trocar as tracks
// (059/RF-5907). Se já houver uma oferta pendente, devolve a mesma.
func (r *Room) restartSubscriberICE(subscriberID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	pc, ok := r.subscribers[subscriberID]
	if !ok || pc.ConnectionState() == webrtc.PeerConnectionStateClosed {
		return "", ErrNoSubscriberPC
	}
	if pc.SignalingState() == webrtc.SignalingStateHaveLocalOffer && pc.LocalDescription() != nil {
		return withVideoBandwidth(pc.LocalDescription().SDP), nil
	}
	offer, err := pc.CreateOffer(&webrtc.OfferOptions{ICERestart: true})
	if err != nil {
		return "", fmt.Errorf("falha ao criar offer de ICE restart do subscriber %s: %w", subscriberID, err)
	}
	gatherComplete := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		return "", fmt.Errorf("falha ao aplicar LocalDescription de ICE restart do subscriber %s: %w", subscriberID, err)
	}
	<-gatherComplete
	log.Printf("[SFU] Subscriber %s: oferta de ICE restart gerada", subscriberID)
	return withVideoBandwidth(pc.LocalDescription().SDP), nil
}

// subscriberCleanupDelay é o prazo para a mídia de um aluno voltar antes de ser fechada (059/C-5911).
var subscriberCleanupDelay = 30 * time.Second

// pcTimer é um temporizador de fechamento ligado à conexão que ele capturou.
type pcTimer struct {
	pc    *webrtc.PeerConnection
	timer *time.Timer
}

// stopTimerLocked desarma e remove o temporizador do aluno no mapa. Exige r.mu.
func stopTimerLocked(timers map[string]pcTimer, subscriberID string) {
	if t, ok := timers[subscriberID]; ok {
		t.timer.Stop()
		delete(timers, subscriberID)
	}
}

// removeSubscriberLocked tira o aluno da sala e desarma os temporizadores dele, por qualquer caminho de fechamento
// (limpeza, oferta nova, remoção pelo painel da 058). Devolve a conexão removida. Exige r.mu (#193).
func (r *Room) removeSubscriberLocked(subscriberID string) (*webrtc.PeerConnection, bool) {
	pc, ok := r.subscribers[subscriberID]
	delete(r.subscribers, subscriberID)
	delete(r.subscriberGen, subscriberID)
	delete(r.estimators, subscriberID)
	if _, ok := r.videos[subscriberID]; ok {
		delete(r.videos, subscriberID)
		r.rebuildFanoutLocked()
	}
	delete(r.layerReason, subscriberID)
	stopTimerLocked(r.mediaDown, subscriberID)
	stopTimerLocked(r.signalingGone, subscriberID)
	return pc, ok
}

// armMediaDown fecha a conexão pc do aluno se ela não voltar a connected no prazo.
func (r *Room) armMediaDown(subscriberID string, pc *webrtc.PeerConnection) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.subscribers[subscriberID] != pc {
		return
	}
	if t, armed := r.mediaDown[subscriberID]; armed {
		if t.pc == pc {
			return
		}
		// Sobra de uma conexão antiga: não pode impedir o temporizador da atual (#193).
		stopTimerLocked(r.mediaDown, subscriberID)
	}
	r.mediaDown[subscriberID] = pcTimer{pc: pc, timer: time.AfterFunc(subscriberCleanupDelay, func() {
		if r.closeSubscriberPC(subscriberID, pc) {
			log.Printf("[SFU] Subscriber %s sem mídia há %s: conexão fechada", subscriberID, subscriberCleanupDelay)
		}
	})}
}

// cancelMediaDown desarma o fechamento da conexão pc do aluno, que voltou a connected.
func (r *Room) cancelMediaDown(subscriberID string, pc *webrtc.PeerConnection) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t, ok := r.mediaDown[subscriberID]; ok && t.pc == pc {
		stopTimerLocked(r.mediaDown, subscriberID)
	}
}

// subscriberLeft arma o fechamento da mídia do aluno que saiu da sinalização; a volta dele desarma.
func (r *Room) subscriberLeft(subscriberID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pc, ok := r.subscribers[subscriberID]
	if !ok {
		return
	}
	stopTimerLocked(r.signalingGone, subscriberID)
	r.signalingGone[subscriberID] = pcTimer{pc: pc, timer: time.AfterFunc(subscriberCleanupDelay, func() {
		if r.closeSubscriberPC(subscriberID, pc) {
			log.Printf("[SFU] Subscriber %s não voltou à sinalização em %s: conexão fechada", subscriberID, subscriberCleanupDelay)
		}
	})}
}

// subscriberReturned desarma o fechamento armado por subscriberLeft.
func (r *Room) subscriberReturned(subscriberID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	stopTimerLocked(r.signalingGone, subscriberID)
}

// closeSubscriberPC fecha a conexão do aluno só se ela ainda for pc: a conferência e a remoção acontecem sob o mesmo
// lock, então uma conexão nova do mesmo aluno nunca é fechada pelo temporizador da antiga (#193). Devolve se fechou.
func (r *Room) closeSubscriberPC(subscriberID string, pc *webrtc.PeerConnection) bool {
	r.mu.Lock()
	if r.subscribers[subscriberID] != pc {
		// Conexão já trocada ou removida: só limpa as sobras deste temporizador.
		for _, timers := range []map[string]pcTimer{r.mediaDown, r.signalingGone} {
			if t, ok := timers[subscriberID]; ok && t.pc == pc {
				stopTimerLocked(timers, subscriberID)
			}
		}
		r.mu.Unlock()
		return false
	}
	r.removeSubscriberLocked(subscriberID)
	r.mu.Unlock()
	r.dropSubscriberStats(subscriberID)
	_ = pc.Close()
	return true
}

// layerCounterSample é a leitura anterior dos contadores de uma camada, para medir taxa e FPS na janela.
type layerCounterSample struct {
	bytes  uint64
	frames uint64
	at     time.Time
}

// runLayerPolicy avalia a camada de cada aluno a cada 2 s, até a sala fechar (059/RF-5912). O estado das decisões e
// as amostras das camadas são só desta goroutine.
func (r *Room) runLayerPolicy() {
	ticker := time.NewTicker(layerEvalInterval)
	defer ticker.Stop()
	states := make(map[string]*layerPolicyState)
	samples := make(map[*publisherLayer]layerCounterSample)
	for {
		select {
		case <-r.closeCh:
			return
		case now := <-ticker.C:
			r.evaluateLayers(now, states, samples)
		}
	}
}

// measureLayers mede a taxa e o FPS de cada camada desde a amostra anterior e devolve as que estão chegando.
func measureLayers(layers map[string]*publisherLayer, samples map[*publisherLayer]layerCounterSample, now time.Time) (map[string]*publisherLayer, map[string]layerStats) {
	active := make(map[string]*publisherLayer, len(layers))
	stats := make(map[string]layerStats, len(layers))
	seen := make(map[*publisherLayer]bool, len(layers))
	for rid, layer := range layers {
		seen[layer] = true
		cur := layerCounterSample{bytes: layer.bytes.Load(), frames: layer.frames.Load(), at: now}
		var st layerStats
		if prev, ok := samples[layer]; ok {
			if dt := now.Sub(prev.at).Seconds(); dt > 0 {
				st.bitrate = float64(cur.bytes-prev.bytes) * 8 / dt
				st.fps = float64(cur.frames-prev.frames) / dt
			}
		}
		samples[layer] = cur
		if last := layer.lastPacket.Load(); last != 0 && now.Sub(time.Unix(0, last)) < layerActiveWindow {
			active[rid] = layer
			stats[rid] = st
		}
	}
	for layer := range samples {
		if !seen[layer] {
			delete(samples, layer)
		}
	}
	return active, stats
}

// evaluateLayers aplica a regra de camada a todos os alunos da sala. Lê a sala sob r.mu e as métricas sob statsMu,
// nunca os dois juntos; o encaminhamento dos pacotes não espera a avaliação.
func (r *Room) evaluateLayers(now time.Time, states map[string]*layerPolicyState, samples map[*publisherLayer]layerCounterSample) {
	r.mu.RLock()
	layers := make(map[string]*publisherLayer, len(r.layers))
	for rid, layer := range r.layers {
		layers[rid] = layer
	}
	videos := make(map[string]*subscriberVideo, len(r.videos))
	for id, v := range r.videos {
		videos[id] = v
	}
	estimators := make(map[string]cc.BandwidthEstimator, len(r.estimators))
	for id, est := range r.estimators {
		estimators[id] = est
	}
	r.mu.RUnlock()

	for id := range states {
		if videos[id] == nil {
			delete(states, id)
		}
	}
	active, stats := measureLayers(layers, samples, now)
	if len(videos) == 0 || len(active) == 0 {
		return
	}

	type decision struct {
		want, reason string
	}
	decisions := make(map[string]decision, len(videos))
	for id, v := range videos {
		st := states[id]
		if st == nil {
			st = newLayerPolicyState(now)
			states[id] = st
		}
		in := layerInputs{current: closestLayer(v.targetRID(), active), layers: stats}
		if est := estimators[id]; est != nil {
			in.estimate = float64(est.GetTargetBitrate())
		}
		r.fillQualityInputs(id, &in, now)
		want, reason := decide(st, in, now)
		decisions[id] = decision{want: want, reason: reason}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for id, d := range decisions {
		v := videos[id]
		if r.videos[id] != v {
			continue
		}
		before := v.targetRID()
		reason := d.reason
		if reason != "" {
			v.mu.Lock()
			v.want = d.want
			v.mu.Unlock()
		}
		rid, needKey := v.retarget(active)
		if rid != before && reason == "" {
			reason = reasonUnavailable
		}
		if needKey {
			r.requestLayerKeyFrameLocked(active[rid])
		}
		if rid != before {
			r.layerReason[id] = reason
			log.Printf("[SFU] Aluno %s camada %s→%s (%s)", id, layerName(before), layerName(rid), reason)
		}
	}
}

// layerName mostra a camada única (sem simulcast) como f, como no painel.
func layerName(rid string) string {
	if rid == "" {
		return "f"
	}
	return rid
}

// videoMissingTimeout é o prazo para o vídeo do professor chegar depois de a mídia dele conectar (059/C-5904).
var videoMissingTimeout = 5 * time.Second

// armVideoWatch arma o vigia do vídeo da publicação gen: se o vídeo não chegar no prazo, avisa onVideoMissing, que
// leva o hub a pedir ao professor uma nova publicação (059/RF-5905).
func (r *Room) armVideoWatch(gen uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.publisherGen != gen || r.videoArrived || r.onVideoMissing == nil {
		return
	}
	r.stopVideoWatchLocked()
	r.videoWatch = time.AfterFunc(videoMissingTimeout, func() {
		r.mu.Lock()
		missing := r.publisherGen == gen && !r.videoArrived
		cb := r.onVideoMissing
		if r.publisherGen == gen {
			r.videoWatch = nil
		}
		r.mu.Unlock()
		if missing && cb != nil {
			log.Printf("[SFU] Vídeo do professor não chegou em %s na sala %s", videoMissingTimeout, r.id)
			cb(r.id)
		}
	})
}

// stopVideoWatchLocked desarma o vigia do vídeo. Exige r.mu.
func (r *Room) stopVideoWatchLocked() {
	if r.videoWatch != nil {
		r.videoWatch.Stop()
		r.videoWatch = nil
	}
}

// keyFrameCooldown é o intervalo mínimo entre PLIs ao professor; os pedidos no intervalo são agrupados num só, enviado
// no fim dele (059/C-5906).
var keyFrameCooldown = time.Second

// requestLayerKeyFrameLocked pede um keyframe à camada, respeitando o intervalo mínimo dela; os pedidos no intervalo
// são agrupados num só, enviado no fim dele (059/C-5906). Exige r.mu.
func (r *Room) requestLayerKeyFrameLocked(layer *publisherLayer) {
	now := time.Now()
	if !layer.lastPLI.IsZero() && now.Sub(layer.lastPLI) < keyFrameCooldown {
		if !layer.pendingPLI {
			layer.pendingPLI = true
			time.AfterFunc(keyFrameCooldown-now.Sub(layer.lastPLI), func() {
				r.mu.Lock()
				defer r.mu.Unlock()
				layer.pendingPLI = false
				if r.layers[layer.rid] == layer {
					r.sendPLILocked(layer)
				}
			})
		}
		return
	}
	r.sendPLILocked(layer)
}

func (r *Room) sendPLILocked(layer *publisherLayer) {
	if layer.ssrc == 0 {
		return
	}
	if r.pliWriter != nil {
		layer.lastPLI = time.Now()
		r.pliWriter(layer.ssrc)
		return
	}
	if r.publisherPC != nil && r.publisherPC.ConnectionState() != webrtc.PeerConnectionStateClosed {
		layer.lastPLI = time.Now()
		// Só o PLI, e só na SSRC da camada: o REMB fixo de 8 Mbps que ia junto saiu (059/RF-5909).
		_ = r.publisherPC.WriteRTCP([]rtcp.Packet{
			&rtcp.PictureLossIndication{MediaSSRC: layer.ssrc},
		})
	}
}

// requestLayerKeyFrame pede keyframe à camada, se ela ainda for da publicação atual.
func (r *Room) requestLayerKeyFrame(layer *publisherLayer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.layers[layer.rid] == layer {
		r.requestLayerKeyFrameLocked(layer)
	}
}

// requestSubscriberKeyFrame pede keyframe só à camada de destino do aluno: a entrada ou o PLI de um aluno não
// gera keyframe nas outras camadas (059/RF-5911).
func (r *Room) requestSubscriberKeyFrame(subscriberID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	video, ok := r.videos[subscriberID]
	if !ok {
		return
	}
	if layer := r.layers[video.targetRID()]; layer != nil {
		r.requestLayerKeyFrameLocked(layer)
	}
}

// RequestKeyFrame pede keyframe a todas as camadas, com o limitador de cada uma: usado quando o pedido não é de um
// aluno só (retomada da pausa, troca de fonte, request-keyframe pela sinalização).
func (r *Room) RequestKeyFrame() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, layer := range r.layers {
		r.requestLayerKeyFrameLocked(layer)
	}
}

func (r *Room) addICECandidate(participantID, candidateStr string) error {
	r.mu.RLock()
	var pc *webrtc.PeerConnection
	if r.publisherID == participantID {
		pc = r.publisherPC
	} else {
		pc = r.subscribers[participantID]
	}
	r.mu.RUnlock()

	if pc == nil {
		return fmt.Errorf("participante %s nao possui PeerConnection ativa", participantID)
	}

	var candidateInit webrtc.ICECandidateInit
	if err := json.Unmarshal([]byte(candidateStr), &candidateInit); err != nil {
		// Se nao for JSON, tenta tratar como string simples
		candidateInit = webrtc.ICECandidateInit{Candidate: candidateStr}
	}

	return pc.AddICECandidate(candidateInit)
}

func (r *Room) publisherDisconnected(participantID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.publisherID == participantID && r.publisherPC != nil {
		log.Printf("[SFU] Publisher %s desconectado temporariamente na sala %s", participantID, r.id)
	}
	return nil
}

func (r *Room) close() {
	r.mu.Lock()
	defer r.mu.Unlock()

	select {
	case <-r.closeCh:
	default:
		close(r.closeCh)
	}

	r.stopVideoWatchLocked()
	for id := range r.mediaDown {
		stopTimerLocked(r.mediaDown, id)
	}
	for id := range r.signalingGone {
		stopTimerLocked(r.signalingGone, id)
	}
	if r.publisherPC != nil {
		_ = r.publisherPC.Close()
		r.publisherPC = nil
	}

	for id, pc := range r.subscribers {
		_ = pc.Close()
		delete(r.subscribers, id)
		delete(r.subscriberGen, id)
		delete(r.estimators, id)
	}
	r.videos = make(map[string]*subscriberVideo)
	r.layerReason = make(map[string]string)
	r.rebuildFanoutLocked()

	r.resetLayersLocked()
	r.videoCodec = nil
	r.audioTrack = nil
}
