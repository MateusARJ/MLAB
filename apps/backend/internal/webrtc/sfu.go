package webrtc

import (
	"fmt"
	"net"
	"os"
	"sync"

	"github.com/MateusARJ/MLAB/apps/backend/internal/room"
	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/interceptor/pkg/gcc"
	"github.com/pion/webrtc/v3"
)

// Limites do estimador de banda (GCC) de cada aluno (059/T5906, plan §3.5). Começa no máximo: o GCC só cai com
// congestionamento de verdade, e uma subida lenta a partir de um valor baixo faria o aluno recém-chegado a f descer
// por banda (revisão de C-5903).
const (
	gccInitialBitrate = 8_000_000
	gccMinBitrate     = 150_000
	gccMaxBitrate     = 8_000_000
)

// Config contém as opções de inicialização do SFU.
type Config struct {
	UDPPortMin uint16
	UDPPortMax uint16
	NAT1To1IP  string
}

// SFUService gerencia as salas e conexões WebRTC via Pion SFU.
type SFUService struct {
	// api cria a PeerConnection do professor, que aceita simulcast (059/RF-5911).
	api *webrtc.API
	// subscriberAPI cria as PeerConnections dos alunos, cada uma com o seu estimador de banda (059/RF-5912).
	subscriberAPI *subscriberAPI
	rooms         map[string]*Room
	mu            sync.RWMutex
	onTrackReady  func(roomID string)
	// onVideoMissing é chamado quando a mídia do professor conecta e o vídeo não chega no prazo (059/RF-5905).
	onVideoMissing func(roomID string)
}

// SetOnVideoMissing define a função executada quando o vídeo do professor não chega à SFU no prazo depois de a mídia
// dele conectar (059/RF-5905). Deve ser chamado antes de servir requisições.
func (s *SFUService) SetOnVideoMissing(fn func(roomID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onVideoMissing = fn
}

// SetOnTrackReady define a função executada quando a primeira track de vídeo de um publisher fica ativa no SFU.
func (s *SFUService) SetOnTrackReady(fn func(roomID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onTrackReady = fn
}

// NewSFUService cria uma nova instância do SFUService configurada com a faixa de portas UDP especificada.
func NewSFUService(cfg Config) (*SFUService, error) {
	if cfg.UDPPortMin == 0 {
		cfg.UDPPortMin = 50000
	}
	if cfg.UDPPortMax == 0 {
		cfg.UDPPortMax = 50100
	}

	settingEngine := webrtc.SettingEngine{}
	// Avisos e erros internos do Pion no log do backend, sem repetição em rajada (059/RF-5901).
	settingEngine.LoggerFactory = newPionLoggerFactory()
	if err := settingEngine.SetEphemeralUDPPortRange(cfg.UDPPortMin, cfg.UDPPortMax); err != nil {
		return nil, fmt.Errorf("falha ao configurar faixa de portas UDP: %w", err)
	}

	// Descarta endereços de link-local / APIPA (169.254.x.x) para evitar timeouts de STUN e rotas mortas
	settingEngine.SetIPFilter(func(ip net.IP) bool {
		return !ip.IsLinkLocalUnicast()
	})

	natIP := cfg.NAT1To1IP
	if natIP == "" {
		natIP = os.Getenv("NAT_1TO1_IP")
	}
	if natIP == "" {
		natIP = os.Getenv("PUBLIC_IP")
	}
	if natIP == "" {
		natIP = room.GetPrimaryPhysicalIP()
	}
	if natIP != "" && natIP != "127.0.0.1" && natIP != "localhost" {
		settingEngine.SetNAT1To1IPs([]string{natIP}, webrtc.ICECandidateTypeHost)
	}

	mediaEngine := &webrtc.MediaEngine{}
	if err := mediaEngine.RegisterDefaultCodecs(); err != nil {
		return nil, fmt.Errorf("falha ao registrar codecs padrao: %w", err)
	}
	// Extensões mid/rid que identificam as camadas do simulcast do professor (059/RF-5911).
	if err := webrtc.ConfigureSimulcastExtensionHeaders(mediaEngine); err != nil {
		return nil, fmt.Errorf("falha ao registrar extensoes de simulcast: %w", err)
	}

	interceptorRegistry := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(mediaEngine, interceptorRegistry); err != nil {
		return nil, fmt.Errorf("falha ao registrar interceptors padrao (NACK/TWCC/RTCP): %w", err)
	}

	api := webrtc.NewAPI(
		webrtc.WithSettingEngine(settingEngine),
		webrtc.WithMediaEngine(mediaEngine),
		webrtc.WithInterceptorRegistry(interceptorRegistry),
	)

	subAPI, err := newSubscriberAPI(settingEngine)
	if err != nil {
		return nil, err
	}

	return &SFUService{
		api:           api,
		subscriberAPI: subAPI,
		rooms:         make(map[string]*Room),
	}, nil
}

// subscriberAPI cria as PeerConnections dos alunos. Cada uma ganha um estimador de banda GCC, sem fila de envio
// (NoOpPacer), alimentado pelo TWCC do navegador do aluno (059/T5906). O interceptor entrega o estimador durante o
// NewPeerConnection, sem dizer de qual conexão ele é; por isso a criação é serializada e o estimador é lido logo depois.
type subscriberAPI struct {
	mu         sync.Mutex
	api        *webrtc.API
	estimators chan cc.BandwidthEstimator
}

func newSubscriberAPI(settingEngine webrtc.SettingEngine) (*subscriberAPI, error) {
	mediaEngine := &webrtc.MediaEngine{}
	if err := mediaEngine.RegisterDefaultCodecs(); err != nil {
		return nil, fmt.Errorf("falha ao registrar codecs padrao dos alunos: %w", err)
	}

	s := &subscriberAPI{estimators: make(chan cc.BandwidthEstimator, 1)}
	congestion, err := cc.NewInterceptor(func() (cc.BandwidthEstimator, error) {
		return gcc.NewSendSideBWE(
			gcc.SendSideBWEInitialBitrate(gccInitialBitrate),
			gcc.SendSideBWEMinBitrate(gccMinBitrate),
			gcc.SendSideBWEMaxBitrate(gccMaxBitrate),
			gcc.SendSideBWEPacer(gcc.NewNoOpPacer()),
		)
	})
	if err != nil {
		return nil, fmt.Errorf("falha ao criar o estimador de banda: %w", err)
	}
	congestion.OnNewPeerConnection(func(_ string, estimator cc.BandwidthEstimator) {
		select {
		case s.estimators <- estimator:
		default:
		}
	})

	// A ordem importa: o estimador fica mais perto da rede e vê o número TWCC que o interceptor seguinte grava.
	registry := &interceptor.Registry{}
	registry.Add(congestion)
	if err := webrtc.ConfigureTWCCHeaderExtensionSender(mediaEngine, registry); err != nil {
		return nil, fmt.Errorf("falha ao configurar o TWCC dos alunos: %w", err)
	}
	if err := webrtc.RegisterDefaultInterceptors(mediaEngine, registry); err != nil {
		return nil, fmt.Errorf("falha ao registrar interceptors padrao dos alunos: %w", err)
	}

	s.api = webrtc.NewAPI(
		webrtc.WithSettingEngine(settingEngine),
		webrtc.WithMediaEngine(mediaEngine),
		webrtc.WithInterceptorRegistry(registry),
	)
	return s, nil
}

// newPeerConnection cria a PeerConnection de um aluno e devolve o estimador de banda dela.
func (s *subscriberAPI) newPeerConnection() (*webrtc.PeerConnection, cc.BandwidthEstimator, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.estimators: // sobra de uma criação que falhou depois de montar os interceptors
	default:
	}
	pc, err := s.api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, nil, err
	}
	select {
	case estimator := <-s.estimators:
		return pc, estimator, nil
	default:
		return pc, nil, nil
	}
}

func (s *SFUService) getOrCreateRoom(roomID string) *Room {
	s.mu.Lock()
	defer s.mu.Unlock()

	room, exists := s.rooms[roomID]
	if !exists {
		room = newRoom(roomID, s.api, s.onTrackReady)
		room.onVideoMissing = s.onVideoMissing
		room.newSubscriberPC = s.subscriberAPI.newPeerConnection
		s.rooms[roomID] = room
	}
	return room
}

func (s *SFUService) getRoom(roomID string) (*Room, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	room, exists := s.rooms[roomID]
	return room, exists
}

// HandlePublisherOffer aceita o SDP Offer do professor, configura os leitores RTP e retorna a SDP Answer.
func (s *SFUService) HandlePublisherOffer(roomID, participantID, sdp string) (string, error) {
	room := s.getOrCreateRoom(roomID)
	return room.handlePublisherOffer(participantID, sdp)
}

// CreateSubscriberOffer adiciona as tracks ativas do professor à PeerConnection do aluno e retorna a SDP Offer.
func (s *SFUService) CreateSubscriberOffer(roomID, subscriberID, publisherID string) (string, error) {
	room, exists := s.getRoom(roomID)
	if !exists {
		return "", fmt.Errorf("sala nao encontrada: %s", roomID)
	}
	return room.createSubscriberOffer(subscriberID, publisherID)
}

// HandleSubscriberAnswer processa a SDP Answer enviada pelo aluno.
func (s *SFUService) HandleSubscriberAnswer(roomID, subscriberID, sdp string) error {
	room, exists := s.getRoom(roomID)
	if !exists {
		return fmt.Errorf("sala nao encontrada: %s", roomID)
	}
	return room.handleSubscriberAnswer(subscriberID, sdp)
}

// AddICECandidate adiciona um candidato ICE à PeerConnection do participante.
func (s *SFUService) AddICECandidate(roomID, participantID, candidateStr string) error {
	room, exists := s.getRoom(roomID)
	if !exists {
		return fmt.Errorf("sala nao encontrada: %s", roomID)
	}
	return room.addICECandidate(participantID, candidateStr)
}

// PublisherDisconnected trata a desconexão temporária ou definitiva do professor.
func (s *SFUService) PublisherDisconnected(roomID, participantID string) error {
	room, exists := s.getRoom(roomID)
	if !exists {
		return nil
	}
	return room.publisherDisconnected(participantID)
}

// RoomClosed destrói todas as conexões da sala e remove da memória.
func (s *SFUService) RoomClosed(roomID string) error {
	s.mu.Lock()
	room, exists := s.rooms[roomID]
	if exists {
		delete(s.rooms, roomID)
	}
	s.mu.Unlock()

	if exists {
		room.close()
	}
	return nil
}

// RestartSubscriberICE gera uma oferta com ICE restart na conexão de mídia existente do aluno (059/RF-5907).
func (s *SFUService) RestartSubscriberICE(roomID, subscriberID string) (string, error) {
	room, exists := s.getRoom(roomID)
	if !exists {
		return "", ErrNoSubscriberPC
	}
	return room.restartSubscriberICE(subscriberID)
}

// SubscriberLeft arma o fechamento da mídia do aluno que saiu da sinalização (059/C-5911).
func (s *SFUService) SubscriberLeft(roomID, subscriberID string) {
	if room, exists := s.getRoom(roomID); exists {
		room.subscriberLeft(subscriberID)
	}
}

// SubscriberReturned desarma o fechamento da mídia do aluno que voltou à sinalização (059/C-5911).
func (s *SFUService) SubscriberReturned(roomID, subscriberID string) {
	if room, exists := s.getRoom(roomID); exists {
		room.subscriberReturned(subscriberID)
	}
}

// RequestSubscriberKeyFrame pede keyframe só à camada que o aluno recebe (059/RF-5911): o vídeo congelado de um aluno
// não força keyframe nas outras camadas.
func (s *SFUService) RequestSubscriberKeyFrame(roomID, subscriberID string) error {
	room, exists := s.getRoom(roomID)
	if !exists {
		return fmt.Errorf("sala nao encontrada: %s", roomID)
	}
	room.requestSubscriberKeyFrame(subscriberID)
	return nil
}

// RequestKeyFrame envia uma solicitação de Keyframe (RTCP PLI) para o publisher da sala.
func (s *SFUService) RequestKeyFrame(roomID string) error {
	room, exists := s.getRoom(roomID)
	if !exists {
		return fmt.Errorf("sala nao encontrada: %s", roomID)
	}
	room.RequestKeyFrame()
	return nil
}
