package signaling

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/MateusARJ/MLAB/apps/backend/internal/chat"
	"golang.org/x/text/unicode/norm"
)

const (
	// Timeout para o professor reconectar após desconexão (media-session.md §10a).
	publisherReconnectTimeout = 30 * time.Second

	// Rate limit do chat (media-session.md §10b).
	chatWindowShort    = 5 * time.Second
	chatWindowShortMax = 5
	chatWindowLong     = 60 * time.Second
	chatWindowLongMax  = 30

	// Limite máximo de mensagens fixadas pelo professor por escopo (público ou privado).
	maxPinnedMessages = 3
)

// envelope empacota uma mensagem recebida com seu remetente.
type envelope struct {
	client *Client
	msg    WsMessage
}

// signal é usado para comunicação interna no hub (timeouts, fechamentos).
type signal int

const (
	sigPublisherTimeout signal = iota
	sigRoomClose
	sigStreamStarted
	sigVideoMissing
)

// maxPublisherRenegotiations é o máximo de publisher-renegotiate até o vídeo chegar (059/C-5904, RN-5902).
const maxPublisherRenegotiations = 2

// chatTracker controla o rate limit de chat por participante.
type chatTracker struct {
	shortWindow []time.Time
	longWindow  []time.Time
}

func (ct *chatTracker) allow() bool {
	now := time.Now()
	cutShort := now.Add(-chatWindowShort)
	cutLong := now.Add(-chatWindowLong)

	// Remove entradas expiradas.
	filtered := ct.shortWindow[:0]
	for _, t := range ct.shortWindow {
		if t.After(cutShort) {
			filtered = append(filtered, t)
		}
	}
	ct.shortWindow = filtered

	filtered = ct.longWindow[:0]
	for _, t := range ct.longWindow {
		if t.After(cutLong) {
			filtered = append(filtered, t)
		}
	}
	ct.longWindow = filtered

	if len(ct.shortWindow) >= chatWindowShortMax || len(ct.longWindow) >= chatWindowLongMax {
		return false
	}
	ct.shortWindow = append(ct.shortWindow, now)
	ct.longWindow = append(ct.longWindow, now)
	return true
}

// SFU é a interface para interação com o módulo WebRTC (implementada em T011).
// Enquanto não há implementação concreta, o hub opera em modo stub (sem mídia).
type SFU interface {
	HandlePublisherOffer(roomID, participantID, sdp string) (answerSDP string, err error)
	CreateSubscriberOffer(roomID, subscriberID, publisherID string) (offerSDP string, err error)
	HandleSubscriberAnswer(roomID, subscriberID, sdp string) error
	AddICECandidate(roomID, participantID, candidate string) error
	PublisherDisconnected(roomID, participantID string) error
	RoomClosed(roomID string) error
	RequestKeyFrame(roomID string) error
	// RequestSubscriberKeyFrame pede keyframe só à camada que o aluno recebe (059/RF-5911).
	RequestSubscriberKeyFrame(roomID, subscriberID string) error
	// RestartSubscriberICE gera uma oferta com ICE restart na conexão de mídia existente do aluno (059/RF-5907).
	RestartSubscriberICE(roomID, subscriberID string) (offerSDP string, err error)
	// SubscriberLeft e SubscriberReturned marcam a saída e a volta do aluno à sinalização: a mídia de quem não volta em
	// 30 s é fechada (059/C-5911).
	SubscriberLeft(roomID, subscriberID string)
	SubscriberReturned(roomID, subscriberID string)
	// RecordQualityReport repassa o quality-report validado do aluno à escolha de camada dele (059/RF-5913).
	RecordQualityReport(roomID, subscriberID string, fps, freezeCount int64)
}

// Hub gerencia todos os clientes WebSocket de uma sala.
// Todo estado interno é escrito exclusivamente pela goroutine run(). As exceções lidas de outras goroutines são
// status (statusMu) e connectedStudents (studentsMu).
type Hub struct {
	roomID      string
	clients     map[string]*Client
	publisherID string

	// status é o estado da sessão. Só a goroutine run() escreve, sempre por writeStatus, e lê sem lock; o handler
	// lê por isClosed, de outra goroutine, por isso o mutex próprio (036/RF-3601).
	statusMu sync.RWMutex
	status   SessionStatus

	chatLimits map[string]*chatTracker
	// qualityReportAt é o último quality-report aceito de cada aluno, para o limite de 1 por segundo (059/C-5910).
	qualityReportAt map[string]time.Time
	streamPaused    bool // indica se a transmissão está pausada pelo professor
	// renegotiations conta os publisher-renegotiate enviados desde o último vídeo que chegou (059/RF-5905).
	renegotiations int
	// videoMissingPending guarda o aviso de vídeo ausente recebido com a transmissão pausada, para tratá-lo na
	// retomada; o vigia da SFU dispara uma vez só (#193).
	videoMissingPending bool

	chatHistory []ChatRecvPayload // mensagens públicas da turma mantidas em memória na sessão
	// privateHistory guarda as conversas privadas por participant_id do aluno (066/RF-6601, RF-6602).
	privateHistory map[string][]privateEntry
	privateSeq     uint64
	sharedFiles    []FileSharedPayload        // arquivos compartilhados pelo professor mantidos em memória na sessão
	pinnedPublic   map[string]bool            // IDs de mensagens públicas fixadas pelo professor (máx 3)
	pinnedPrivate  map[string]map[string]bool // targetID -> IDs de mensagens privadas fixadas pelo professor (máx 3)

	register   chan *Client
	unregister chan *Client
	inbound    chan *envelope
	internal   chan signal // sinais internos (timeouts, fechamentos, streamStarted)
	fileShared chan FileSharedPayload

	// done é fechado pela goroutine run() quando ela termina, depois do encerramento da sessão (041/RF-4101). Todo
	// envio aos canais do hub também escuta done, para nunca bloquear depois disso (041/RF-4103).
	done chan struct{}

	publisherTimer *time.Timer
	sfu            SFU // nil até T011

	// connectedStudents mapeia a matrícula normalizada (studentKey) ao participant_id do aluno
	// registrado (RN-04, ADR 0010). Só a goroutine run() escreve; o join lê por
	// HasConnectedStudent, de outra goroutine, por isso o mutex próprio (027/RNF-2702).
	studentsMu        sync.RWMutex
	connectedStudents map[string]string

	// Moderação pelo painel (058). moderationMu protege ban e tranca, lidos pelo join; commands leva as ações à run().
	moderationMu sync.RWMutex
	mod          moderationState
	commands     chan func()

	// onAudit é chamado (na goroutine do hub) a cada conexão, desconexão ou recusa, para a auditoria (058/RF-5817).
	onAudit func(roomID string, e AuditEntry)

	// onClosed é chamado (na goroutine do hub) quando a sala é encerrada pelo WebSocket
	// (end-session ou timeout de reconexão), para liberar recursos fora do hub, como arquivos.
	onClosed func(roomID string)

	// onStatusChanged é chamado (na goroutine do hub) quando o status da sessão muda para `publishing` ou
	// `reconnecting`, para que o store da sala acompanhe a transmissão (035/RF-3501). O `closed` segue por onClosed.
	onStatusChanged func(roomID string, status SessionStatus)
}

// hubCallbacks reúne os avisos opcionais que o hub dá para fora, sempre na sua goroutine.
type hubCallbacks struct {
	onClosed        func(roomID string)
	onStatusChanged func(roomID string, status SessionStatus)
	onAudit         func(roomID string, e AuditEntry)
}

// newHub cria e inicia um Hub para a sala especificada.
// onClosed é opcional e recebe o roomID quando a sala é encerrada pelo hub.
func newHub(roomID string, sfu SFU, onClosed ...func(roomID string)) *Hub {
	var cb hubCallbacks
	if len(onClosed) > 0 {
		cb.onClosed = onClosed[0]
	}
	return newHubWithCallbacks(roomID, sfu, cb)
}

// newHubWithCallbacks cria e inicia um Hub com os avisos de encerramento e de mudança de status.
// Os callbacks são fixados antes de a goroutine run() começar.
func newHubWithCallbacks(roomID string, sfu SFU, cb hubCallbacks) *Hub {
	h := &Hub{
		roomID:          roomID,
		clients:         make(map[string]*Client),
		chatLimits:      make(map[string]*chatTracker),
		qualityReportAt: make(map[string]time.Time),
		chatHistory:     make([]ChatRecvPayload, 0, 50),
		sharedFiles:     make([]FileSharedPayload, 0, 10),
		pinnedPublic:    make(map[string]bool),
		pinnedPrivate:   make(map[string]map[string]bool),
		status:          SessionWaiting,
		register:        make(chan *Client),
		unregister:      make(chan *Client),
		inbound:         make(chan *envelope, 256),
		internal:        make(chan signal, 8),
		fileShared:      make(chan FileSharedPayload, 16),
		done:            make(chan struct{}),
		sfu:             sfu,

		connectedStudents: make(map[string]string),
		mod:               newModerationState(),
		commands:          make(chan func()),

		onClosed:        cb.onClosed,
		onStatusChanged: cb.onStatusChanged,
		onAudit:         cb.onAudit,
	}
	go h.run()
	return h
}

// setStatus muda o status da sessão e, se ele mudou, avisa onStatusChanged (035/RF-3501). O encerramento não passa
// por aqui: onRoomClose e onPublisherTimeout gravam `closed` direto e avisam por onClosed (033).
// Só pode ser chamado na goroutine run().
func (h *Hub) setStatus(s SessionStatus) {
	if h.status == s {
		return
	}
	h.writeStatus(s)
	if h.onStatusChanged != nil && s != SessionClosed {
		h.onStatusChanged(h.roomID, s)
	}
}

// writeStatus é o único ponto que atribui o status, sob statusMu, sem chamar callbacks com o lock tomado
// (036/RNF-3602). Só pode ser chamado na goroutine run().
func (h *Hub) writeStatus(s SessionStatus) {
	h.statusMu.Lock()
	h.status = s
	h.statusMu.Unlock()
}

// isClosed informa se a sessão do hub foi encerrada. Seguro para chamar de qualquer goroutine (036/RF-3601).
func (h *Hub) isClosed() bool {
	h.statusMu.RLock()
	defer h.statusMu.RUnlock()
	return h.status == SessionClosed
}

// run é o loop central do Hub — única goroutine que toca o estado. Termina quando a sessão encerra (end-session,
// encerramento pelo REST ou timeout de reconexão): libera o estado da sala e fecha done (041/RF-4101 e RF-4102).
// O término é conferido depois de cada evento, pois os três encerramentos chegam por aqui (route, sigRoomClose e
// sigPublisherTimeout).
func (h *Hub) run() {
	for {
		select {
		case c := <-h.register:
			h.onRegister(c)

		case c := <-h.unregister:
			h.onUnregister(c)

		case env := <-h.inbound:
			h.route(env)

		case sig := <-h.internal:
			switch sig {
			case sigPublisherTimeout:
				h.onPublisherTimeout()
			case sigRoomClose:
				h.onRoomClose()
			case sigStreamStarted:
				h.onStreamStarted()
			case sigVideoMissing:
				h.onVideoMissing()
			}

		case f := <-h.fileShared:
			h.sharedFiles = append(h.sharedFiles, f)
			h.broadcastAll(TypeFileShared, f)

		case fn := <-h.commands:
			fn()
		}

		if h.isClosed() {
			h.release()
			close(h.done)
			return
		}
	}
}

// ── Registro / Desregistro ────────────────────────────────────────────────────

// normalizeStudentID é a chave da regra de sessão única: ignora espaços nas pontas e
// maiúsculas (005/C-501). A matrícula só aceita letras ASCII, então equivale a EqualFold.
func normalizeStudentID(studentID string) string {
	return strings.ToUpper(strings.TrimSpace(studentID))
}

// studentKey devolve a chave da matrícula de um aluno, ou "" para professor e aluno sem matrícula.
func studentKey(c *Client) string {
	if c.role != RoleAluno {
		return ""
	}
	return normalizeStudentID(c.studentID)
}

// HasConnectedStudent informa se há aluno registrado na sala com a matrícula informada
// (RN-04, ADR 0010). Seguro para chamar de qualquer goroutine (027/RNF-2702).
func (h *Hub) HasConnectedStudent(studentID string) bool {
	key := normalizeStudentID(studentID)
	if key == "" {
		return false
	}
	h.studentsMu.RLock()
	defer h.studentsMu.RUnlock()
	_, ok := h.connectedStudents[key]
	return ok
}

func (h *Hub) onRegister(c *Client) {
	// Sessão encerrada (037/RF-3701): o cliente que chega depois do encerramento recebe room-closed e é fechado, como
	// quem estava na sala; não entra em clients, não reserva matrícula e não muda status, publisher nem SFU. O
	// unregister que o readPump envia em seguida é ignorado, pois o cliente não está em clients.
	if h.status == SessionClosed {
		log.Printf("hub[%s]: sessão encerrada; recusando %s %s", h.roomID, c.role, c.participantID)
		c.sendJSON(TypeRoomClosed, struct{}{})
		c.close()
		return
	}

	// Aluno banido pelo painel (token antigo) é recusado com 4003 e não entra na sala (058/RF-5822).
	if h.refuseBanned(c) {
		return
	}

	// Sessão única (RN-04, ADR 0010): se outro aluno com a mesma matrícula já está conectado,
	// a conexão nova é recusada com 4002 e não entra na sala; a conexão existente não muda
	// (027/RF-2703). O unregister da conexão recusada é ignorado, pois ela não está em clients.
	key := studentKey(c)
	if key != "" {
		h.studentsMu.RLock()
		ownerID, inUse := h.connectedStudents[key]
		h.studentsMu.RUnlock()
		if inUse && ownerID != c.participantID {
			log.Printf("hub[%s]: matrícula já conectada por %s; recusando a conexão de %s", h.roomID, ownerID, c.participantID)
			c.closeWithCode(CloseStudentIDInUse, closeStudentIDInUseReason)
			return
		}
	}

	// Uma conexão anterior do mesmo participante (mesmo token) é encerrada com 4001 Duplicate
	// Session (027/RF-2704). A limpeza do registro antigo acontece no onUnregister dela.
	if oldClient, exists := h.clients[c.participantID]; exists && oldClient != c {
		log.Printf("hub[%s]: substituindo conexão anterior do participante %s (%s)", h.roomID, c.role, c.participantID)
		oldClient.closeWithCode(CloseDuplicateSession, closeDuplicateSessionReason)
		h.audit(oldClient, "disconnect", fmt.Sprintf("%s (código %d)", reasonReplaced, CloseDuplicateSession))
	}
	if key != "" {
		h.studentsMu.Lock()
		h.connectedStudents[key] = c.participantID
		h.studentsMu.Unlock()
	}

	// Se o professor está se conectando ou reconectando, cancela timer de timeout se ativo
	if c.role == RoleProfessor {
		if h.publisherTimer != nil {
			h.publisherTimer.Stop()
			h.publisherTimer = nil
		}
		h.publisherID = c.participantID
		if h.status == SessionReconnecting || h.status == SessionWaiting {
			h.setStatus(SessionPublishing)
		}
		log.Printf("hub[%s]: professor ativo na sala (status=%s)", h.roomID, h.status)
	}

	h.clients[c.participantID] = c
	h.chatLimits[c.participantID] = &chatTracker{}

	// Notifica os outros do novo participante.
	h.broadcastExcept(c.participantID, TypeParticipantJoined, ParticipantJoinedPayload{
		ParticipantID: c.participantID,
		Name:          c.name,
		StudentID:     c.studentID,
		Role:          c.role,
	})

	// Envia estado atual da sala ao novo cliente.
	c.sendJSON(TypeSessionState, SessionStatePayload{
		Status:            h.status,
		ParticipantsCount: len(h.clients),
	})

	// Se a transmissão estiver pausada, notifica o novo cliente.
	if h.streamPaused {
		c.sendJSON(TypeStreamPaused, StreamPausedPayload{
			Paused: true,
		})
	}

	// Envia histórico de mensagens públicas do chat ao novo cliente
	if len(h.chatHistory) > 0 {
		c.sendJSON(TypeChatHistory, ChatHistoryPayload{
			Messages: h.chatHistory,
		})
	}

	h.sendPrivateHistory(c)

	// Envia histórico de arquivos compartilhados pelo professor ao novo cliente
	if len(h.sharedFiles) > 0 {
		c.sendJSON(TypeFilesHistory, FilesHistoryPayload{
			Files: h.sharedFiles,
		})
	}

	// Estado da moderação: chat pausado, aviso fixado e silêncio do próprio aluno (058/RF-5823, RF-5826, RF-5827).
	h.sendModerationState(c)

	// O aluno voltou à sinalização: a mídia dele, se ainda existir, continua (059/RF-5906, C-5911).
	if c.role == RoleAluno && h.sfu != nil {
		h.sfu.SubscriberReturned(h.roomID, c.participantID)
	}

	// Atualiza lista de participantes para todos.
	h.broadcastParticipantsUpdate()

	log.Printf("hub[%s]: %s %s registrado (total=%d)",
		h.roomID, c.role, c.participantID, len(h.clients))
	h.audit(c, "connect", "")
}

func (h *Hub) onUnregister(c *Client) {
	existing, ok := h.clients[c.participantID]
	if !ok || existing != c {
		// Conexão obsoleta que já foi substituída por uma mais recente do mesmo participante.
		log.Printf("hub[%s]: ignorando unregister de conexão obsoleta do participante %s", h.roomID, c.participantID)
		return
	}

	delete(h.clients, c.participantID)
	delete(h.chatLimits, c.participantID)
	delete(h.qualityReportAt, c.participantID)
	c.close()

	// Libera a matrícula do aluno que saiu (027/RF-2705).
	if key := studentKey(c); key != "" {
		h.studentsMu.Lock()
		if h.connectedStudents[key] == c.participantID {
			delete(h.connectedStudents, key)
		}
		h.studentsMu.Unlock()
	}

	h.broadcastExcept(c.participantID, TypeParticipantLeft, ParticipantLeftPayload{
		ParticipantID: c.participantID,
	})

	// Atualiza lista de participantes para todos.
	h.broadcastParticipantsUpdate()

	log.Printf("hub[%s]: %s %s desconectado (total=%d)",
		h.roomID, c.role, c.participantID, len(h.clients))
	h.audit(c, "disconnect", leaveDetail(c))

	// A mídia do aluno sobrevive a uma queda rápida da sinalização; se ele não voltar no prazo, a SFU a fecha
	// (059/RF-5906, C-5911).
	if c.role == RoleAluno && h.sfu != nil {
		h.sfu.SubscriberLeft(h.roomID, c.participantID)
	}

	// Se era o publisher, inicia o timer de reconexão (§10a).
	if c.participantID == h.publisherID && h.status == SessionPublishing {
		h.setStatus(SessionReconnecting)
		h.broadcastAll(TypeSessionState, SessionStatePayload{
			Status:            SessionReconnecting,
			ParticipantsCount: len(h.clients),
		})
		log.Printf("hub[%s]: publisher desconectado, reconexão em %s", h.roomID, publisherReconnectTimeout)

		h.publisherTimer = time.AfterFunc(publisherReconnectTimeout, func() {
			h.sendSignal(sigPublisherTimeout)
		})

		if h.sfu != nil {
			_ = h.sfu.PublisherDisconnected(h.roomID, c.participantID)
		}
	}
}

// ── Roteamento de mensagens ───────────────────────────────────────────────────

func (h *Hub) route(env *envelope) {
	c := env.client
	existing, ok := h.clients[c.participantID]
	if !ok || existing != c {
		return
	}

	switch env.msg.Type {
	case TypePublishRequest:
		h.onPublishRequest(c)
	case TypeSubscribeRequest:
		h.onSubscribeRequest(c, env.msg)
	case TypeOffer:
		h.onOffer(c, env.msg)
	case TypeAnswer:
		h.onAnswer(c, env.msg)
	case TypeIceCandidate:
		h.onIceCandidate(c, env.msg)
	case TypeChatMessage:
		h.onChatMessage(c, env.msg)
	case TypeStreamPause:
		h.onStreamPause(c, env.msg)
	case TypeRequestKeyFrame:
		h.onRequestKeyFrame(c, time.Now())
	case TypeRaiseHand:
		h.onRaiseHand(c, env.msg)
	case TypeLowerHand:
		h.onLowerHand(c, env.msg)
	case TypePinMessage:
		h.onPinMessage(c, env.msg)
	case TypeEndSession:
		h.onEndSession(c)
	case TypePublisherRenegotiate:
		// Só o servidor envia; vinda de um cliente, é ignorada (059/RNF-5907).
	case TypeQualityReport:
		h.onQualityReport(c, env.msg, time.Now())
	default:
		c.sendError("UNKNOWN_TYPE", fmt.Sprintf("tipo desconhecido: %s", env.msg.Type))
	}
}

// ── Handlers individuais ──────────────────────────────────────────────────────

// qualityReportInterval é o intervalo mínimo entre dois quality-report aceitos do mesmo aluno (059/C-5910).
const qualityReportInterval = time.Second

// onQualityReport aceita o relatório de recepção só de aluno, no máximo 1 por segundo, e só sobre a própria conexão:
// o payload não diz de quem é, e a SFU usa o participantID da conexão (059/RNF-5907). Relatório inválido ou em excesso
// é descartado em silêncio, sem erro ao cliente (C-5910).
func (h *Hub) onQualityReport(c *Client, msg WsMessage, now time.Time) {
	if c.role != RoleAluno || h.sfu == nil {
		return
	}
	if last, ok := h.qualityReportAt[c.participantID]; ok && now.Sub(last) < qualityReportInterval {
		return
	}
	report, ok := parseQualityReport(msg.Payload)
	if !ok {
		return
	}
	h.qualityReportAt[c.participantID] = now
	h.sfu.RecordQualityReport(h.roomID, c.participantID, report.FPS, report.FreezeCount)
}

func (h *Hub) onPublishRequest(c *Client) {
	if c.role != RoleProfessor {
		c.sendError("FORBIDDEN", "apenas o professor pode publicar")
		return
	}

	// Cancela timer ativo (professor reconectou antes do timeout expirar).
	if h.publisherTimer != nil {
		h.publisherTimer.Stop()
		h.publisherTimer = nil
	}

	h.publisherID = c.participantID
	h.setStatus(SessionPublishing)
	// Publicação nova: o vigia da SFU recomeça, e um aviso pendente da anterior não vale mais (#193).
	h.videoMissingPending = false

	c.sendJSON(TypePublishApproved, PublishApprovedPayload{PublisherID: c.participantID})
	h.broadcastExcept(c.participantID, TypeSessionState, SessionStatePayload{
		Status:            SessionPublishing,
		ParticipantsCount: len(h.clients),
	})

	log.Printf("hub[%s]: publisher aprovado: %s", h.roomID, c.participantID)
}

func (h *Hub) onSubscribeRequest(c *Client, msg WsMessage) {
	if c.role != RoleAluno {
		c.sendError("FORBIDDEN", "apenas alunos podem assinar a transmissão")
		return
	}
	var p SubscribeRequestPayload
	if len(msg.Payload) > 0 {
		_ = json.Unmarshal(msg.Payload, &p)
	}
	publisherID := p.PublisherID
	if publisherID == "" {
		publisherID = h.publisherID
	}
	if h.sfu == nil {
		c.sendError("SFU_UNAVAILABLE", "SFU não inicializado")
		return
	}
	if h.status == SessionWaiting || h.status == SessionReconnecting {
		// Professor ainda não começou a transmitir — notifica estado de espera amigável
		c.sendJSON(TypeSessionState, SessionStatePayload{
			Status:            h.status,
			ParticipantsCount: len(h.clients),
		})
		return
	}

	// Reinício de ICE na mesma conexão (059/RF-5907); sem conexão para reiniciar, vira uma assinatura normal.
	if p.ICERestart {
		if offerSDP, err := h.sfu.RestartSubscriberICE(h.roomID, c.participantID); err == nil {
			log.Printf("hub[%s]: reinício de ICE do aluno %s", h.roomID, c.participantID)
			c.sendJSON(TypeOffer, SDPPayload{SDP: offerSDP})
			return
		}
	}

	offerSDP, err := h.sfu.CreateSubscriberOffer(h.roomID, c.participantID, publisherID)
	if err != nil {
		c.sendJSON(TypeSessionState, SessionStatePayload{
			Status:            SessionWaiting,
			ParticipantsCount: len(h.clients),
		})
		return
	}
	// Sem PLI aqui: a SFU pede um keyframe quando a conexão do aluno fica connected (059/RF-5908).
	c.sendJSON(TypeOffer, SDPPayload{SDP: offerSDP})
}

func (h *Hub) onOffer(c *Client, msg WsMessage) {
	var p SDPPayload
	if err := json.Unmarshal(msg.Payload, &p); err != nil {
		c.sendError("INVALID_PAYLOAD", "payload de offer inválido")
		return
	}
	if h.sfu == nil {
		c.sendError("SFU_UNAVAILABLE", "SFU não inicializado")
		return
	}
	answerSDP, err := h.sfu.HandlePublisherOffer(h.roomID, c.participantID, p.SDP)
	if err != nil {
		log.Printf("hub[%s]: HandlePublisherOffer: %v", h.roomID, err)
		c.sendError("SFU_ERROR", "erro ao processar offer")
		return
	}
	c.sendJSON(TypeAnswer, SDPPayload{SDP: answerSDP})
}

func (h *Hub) onAnswer(c *Client, msg WsMessage) {
	var p SDPPayload
	if err := json.Unmarshal(msg.Payload, &p); err != nil {
		c.sendError("INVALID_PAYLOAD", "payload de answer inválido")
		return
	}
	if h.sfu == nil {
		return
	}
	if err := h.sfu.HandleSubscriberAnswer(h.roomID, c.participantID, p.SDP); err != nil {
		log.Printf("hub[%s]: HandleSubscriberAnswer: %v", h.roomID, err)
		c.sendError("SFU_ERROR", "erro ao processar answer")
	}
}

func (h *Hub) onIceCandidate(c *Client, msg WsMessage) {
	var p IceCandidatePayload
	if err := json.Unmarshal(msg.Payload, &p); err != nil {
		c.sendError("INVALID_PAYLOAD", "payload de ice-candidate inválido")
		return
	}
	if h.sfu == nil {
		return // silencioso durante setup
	}
	if err := h.sfu.AddICECandidate(h.roomID, c.participantID, p.Candidate); err != nil {
		log.Printf("hub[%s]: AddICECandidate: %v", h.roomID, err)
	}
}

func (h *Hub) onChatMessage(c *Client, msg WsMessage) {
	var p ChatSendPayload
	if err := json.Unmarshal(msg.Payload, &p); err != nil {
		c.sendError("INVALID_PAYLOAD", "payload de chat-message inválido")
		return
	}

	trimmed := strings.TrimSpace(p.Content)
	if len(trimmed) == 0 {
		return // descarta vazio
	}

	// Chat pausado ou aluno silenciado pelo painel (058/RF-5823, RF-5826).
	if h.chatBlocked(c) {
		return
	}

	// Rate limit (§10b).
	if tracker, ok := h.chatLimits[c.participantID]; ok {
		if !tracker.allow() {
			c.sendError("CHAT_RATE_LIMITED", "muitas mensagens, aguarde")
			return
		}
	}

	// Máscara de segurança para termos ofensivos / palavrões (chat público e privado)
	// Garante padrão UTF-8 válido e normalização canônica Unicode (NFC)
	cleanContent := norm.NFC.String(strings.ToValidUTF8(trimmed, ""))

	// Máscara de segurança para termos ofensivos / palavrões (chat público e privado)
	masked := chat.MaskProfanity(cleanContent)
	sanitized := html.EscapeString(masked)

	targetID := p.TargetID
	if p.IsPrivate && targetID == "" && c.role == RoleAluno {
		targetID = h.publisherID
	}

	chatPayload := ChatRecvPayload{
		MessageID:     hubNewID(),
		ParticipantID: c.participantID,
		Name:          c.name,
		Role:          c.role,
		StudentID:     c.studentID,
		Content:       sanitized,
		IsPrivate:     p.IsPrivate,
		TargetID:      targetID,
		SentAt:        time.Now().UTC().Format(time.RFC3339),
	}

	if p.IsPrivate {
		h.storePrivate(h.conversationOf(c, p.TargetID), chatPayload)
		data := buildMsg(TypeChatMessage, chatPayload)
		// Envia de volta para o remetente para feedback imediato
		c.safeSend(data)

		if c.role == RoleAluno {
			// Aluno mandando mensagem privada: apenas professor(es) recebem
			for _, client := range h.clients {
				if client.role == RoleProfessor && client.participantID != c.participantID {
					client.safeSend(data)
				}
			}
		} else if c.role == RoleProfessor {
			// Professor enviando mensagem privada
			if p.TargetID != "" {
				if target, ok := h.clients[p.TargetID]; ok {
					target.safeSend(data)
				}
			}
		}
	} else {
		h.chatHistory = append(h.chatHistory, chatPayload)
		if len(h.chatHistory) > 200 {
			h.chatHistory = h.chatHistory[len(h.chatHistory)-200:]
		}
		h.broadcastAll(TypeChatMessage, chatPayload)
	}
}

func (h *Hub) onStreamPause(c *Client, msg WsMessage) {
	if c.role != RoleProfessor {
		c.sendError("FORBIDDEN", "apenas o professor pode pausar ou retomar a transmissão")
		return
	}
	var p StreamPauseSendPayload
	if err := json.Unmarshal(msg.Payload, &p); err != nil {
		c.sendError("INVALID_PAYLOAD", "payload de stream-pause inválido")
		return
	}
	h.streamPaused = p.Paused
	log.Printf("hub[%s]: transmissão pausada=%v pelo professor %s", h.roomID, h.streamPaused, c.participantID)
	h.broadcastAll(TypeStreamPaused, StreamPausedPayload{
		Paused: h.streamPaused,
	})
	if !h.streamPaused && h.sfu != nil {
		_ = h.sfu.RequestKeyFrame(h.roomID)
	}
	// Aviso de vídeo ausente que chegou durante a pausa: trata agora (059/RF-5905, #193).
	if !h.streamPaused && h.videoMissingPending {
		h.onVideoMissing()
	}
}

func (h *Hub) onEndSession(c *Client) {
	if c.role != RoleProfessor {
		c.sendError("FORBIDDEN", "apenas o professor pode encerrar a transmissão")
		return
	}
	log.Printf("hub[%s]: encerramento solicitado pelo professor %s", h.roomID, c.participantID)
	h.onRoomClose()
}

// ── Sinais internos ───────────────────────────────────────────────────────────

func (h *Hub) onPublisherTimeout() {
	if h.status != SessionReconnecting {
		return // professor reconectou a tempo
	}
	log.Printf("hub[%s]: timeout de reconexão — encerrando sala", h.roomID)
	h.closeSession()
}

func (h *Hub) onRoomClose() {
	log.Printf("hub[%s]: sala encerrada pelo professor", h.roomID)
	h.closeSession()
}

// closeSession encerra a sessão: avisa e fecha todos os clientes, libera as matrículas, a SFU e os recursos de fora
// (onClosed). Depois dela, run() termina (041/RF-4101).
func (h *Hub) closeSession() {
	h.writeStatus(SessionClosed)
	h.broadcastAll(TypeRoomClosed, struct{}{})
	for _, c := range h.clients {
		c.close()
		h.audit(c, "disconnect", reasonRoomClosed)
	}
	h.clients = make(map[string]*Client)
	h.studentsMu.Lock()
	h.connectedStudents = make(map[string]string)
	h.studentsMu.Unlock()
	if h.sfu != nil {
		_ = h.sfu.RoomClosed(h.roomID)
	}
	if h.onClosed != nil {
		h.onClosed(h.roomID)
	}
}

func (h *Hub) onStreamStarted() {
	h.renegotiations = 0
	h.videoMissingPending = false
	h.setStatus(SessionPublishing)
	log.Printf("hub[%s]: faixa de vídeo ativa — disparando stream-started para todos os participantes", h.roomID)
	h.broadcastAll(TypeStreamStarted, StreamStartedPayload{
		PublisherID: h.publisherID,
	})
	h.broadcastAll(TypeSessionState, SessionStatePayload{
		Status:            SessionPublishing,
		ParticipantsCount: len(h.clients),
	})
	if h.sfu != nil {
		_ = h.sfu.RequestKeyFrame(h.roomID)
	}
}

// release libera o estado que a sala encerrada não usa mais: chat, arquivos, fixados, limites de chat e o timer de
// reconexão. O hub fica no mapa do handler só como marcador para recusar conexões (037/RF-3702, 041/RF-4102).
// Só pode ser chamado na goroutine run(), depois do encerramento.
func (h *Hub) release() {
	if h.publisherTimer != nil {
		h.publisherTimer.Stop()
		h.publisherTimer = nil
	}
	h.clients = make(map[string]*Client)
	h.chatLimits = nil
	h.qualityReportAt = make(map[string]time.Time)
	h.chatHistory = nil
	h.privateHistory = nil
	h.sharedFiles = nil
	h.pinnedPublic = nil
	h.pinnedPrivate = nil
	// Ban, silêncio, tranca, pausa e aviso valem só enquanto a sala existir (058/RN-5803).
	h.moderationMu.Lock()
	h.mod = newModerationState()
	h.moderationMu.Unlock()
}

// terminated informa, sem bloquear, se a goroutine run() já terminou. Os canais com buffer (internal, inbound,
// fileShared) aceitam envio mesmo sem leitor, e o select escolhe ao acaso entre casos prontos; por isso o término é
// conferido antes do envio.
func (h *Hub) terminated() bool {
	select {
	case <-h.done:
		return true
	default:
		return false
	}
}

// sendSignal entrega um sinal interno à goroutine run(), ou o descarta se ela já terminou (041/RF-4103).
func (h *Hub) sendSignal(sig signal) {
	if h.terminated() {
		return
	}
	select {
	case h.internal <- sig:
	case <-h.done:
	}
}

// enroll entrega o cliente ao hub para registro. Se a goroutine run() já terminou, o cliente recebe room-closed e é
// fechado, como no registro em sessão encerrada (037/RF-3701), e enroll devolve false (041/RF-4103).
func (h *Hub) enroll(c *Client) bool {
	select {
	case h.register <- c:
		return true
	case <-h.done:
		c.sendJSON(TypeRoomClosed, struct{}{})
		c.close()
		return false
	}
}

// deliver entrega ao hub uma mensagem lida do cliente. Devolve false se a goroutine run() já terminou (041/RF-4103).
func (h *Hub) deliver(env *envelope) bool {
	if h.terminated() {
		return false
	}
	select {
	case h.inbound <- env:
		return true
	case <-h.done:
		return false
	}
}

// leave avisa o hub de que a conexão do cliente terminou; sem efeito se a goroutine run() já terminou (041/RF-4103).
func (h *Hub) leave(c *Client) {
	select {
	case h.unregister <- c:
	case <-h.done:
	}
}

// onVideoMissing pede ao professor que refaça a publicação quando o vídeo dele não chegou à SFU, até
// maxPublisherRenegotiations vezes até o vídeo chegar. Sem professor publicando, não faz nada; com a transmissão
// pausada, guarda o aviso para a retomada (059/RF-5905, #193).
func (h *Hub) onVideoMissing() {
	h.videoMissingPending = false
	if h.status != SessionPublishing || h.publisherID == "" {
		return
	}
	// Com a transmissão pausada, o aviso fica pendente até a retomada (#193).
	if h.streamPaused {
		h.videoMissingPending = true
		log.Printf("hub[%s]: vídeo do professor não chegou com a transmissão pausada; tratado na retomada", h.roomID)
		return
	}
	pub, ok := h.clients[h.publisherID]
	if !ok {
		return
	}
	if h.renegotiations >= maxPublisherRenegotiations {
		log.Printf("hub[%s]: vídeo do professor ainda não chegou e as %d renegociações já foram pedidas", h.roomID, maxPublisherRenegotiations)
		return
	}
	h.renegotiations++
	log.Printf("hub[%s]: vídeo do professor não chegou; pedindo nova publicação (tentativa %d de %d)", h.roomID, h.renegotiations, maxPublisherRenegotiations)
	pub.sendJSON(TypePublisherRenegotiate, PublisherRenegotiatePayload{Attempt: h.renegotiations, Reason: "no-video"})
}

// VideoMissing é chamado externamente quando o vídeo do professor não chega à SFU no prazo (059/RF-5905).
func (h *Hub) VideoMissing() {
	h.sendSignal(sigVideoMissing)
}

// BroadcastStreamStarted é chamado externamente quando o SFU inicializa a track de vídeo do professor.
func (h *Hub) BroadcastStreamStarted() {
	h.sendSignal(sigStreamStarted)
}

// BroadcastRoomClosed é chamado externamente (ex: pelo handler REST de close). Sem efeito se o hub já terminou.
func (h *Hub) BroadcastRoomClosed() {
	h.sendSignal(sigRoomClose)
}

// BroadcastFileShared é chamado externamente quando o professor faz upload de arquivo na sala. Sem efeito se o hub já
// terminou.
func (h *Hub) BroadcastFileShared(payload FileSharedPayload) {
	if h.terminated() {
		return
	}
	select {
	case h.fileShared <- payload:
	default:
		log.Printf("hub[%s]: buffer de fileShared cheio", h.roomID)
	}
}

// broadcastParticipantsUpdate envia a lista atualizada de participantes conectados.
func (h *Hub) broadcastParticipantsUpdate() {
	list := make([]ParticipantInfo, 0, len(h.clients))
	for _, client := range h.clients {
		var raisedAtStr string
		if client.handRaised && !client.handRaisedAt.IsZero() {
			raisedAtStr = client.handRaisedAt.UTC().Format(time.RFC3339)
		}
		list = append(list, ParticipantInfo{
			ParticipantID: client.participantID,
			Name:          client.name,
			StudentID:     client.studentID,
			Role:          client.role,
			HandRaised:    client.handRaised,
			HandRaisedAt:  raisedAtStr,
		})
	}
	h.broadcastAll(TypeParticipantsUpdate, ParticipantsUpdatePayload{
		Count:        len(list),
		Participants: list,
	})
}

func (h *Hub) onRaiseHand(c *Client, msg WsMessage) {
	if c.role != RoleAluno {
		c.sendError("FORBIDDEN", "apenas alunos podem levantar a mão")
		return
	}

	raised := true
	if len(msg.Payload) > 0 {
		var p RaiseHandPayload
		if err := json.Unmarshal(msg.Payload, &p); err == nil {
			raised = p.Raised
		}
	}

	c.handRaised = raised
	var raisedAtStr string
	if raised {
		c.handRaisedAt = time.Now()
		raisedAtStr = c.handRaisedAt.UTC().Format(time.RFC3339)
		log.Printf("hub[%s]: aluno %s (%s) levantou a mão", h.roomID, c.name, c.participantID)
	} else {
		c.handRaisedAt = time.Time{}
		log.Printf("hub[%s]: aluno %s (%s) abaixou a mão", h.roomID, c.name, c.participantID)
	}

	h.broadcastAll(TypeHandUpdated, HandUpdatedPayload{
		ParticipantID: c.participantID,
		Name:          c.name,
		StudentID:     c.studentID,
		Raised:        c.handRaised,
		RaisedAt:      raisedAtStr,
	})
	h.broadcastParticipantsUpdate()
}

func (h *Hub) onLowerHand(c *Client, msg WsMessage) {
	if c.role == RoleProfessor {
		var p LowerHandPayload
		if len(msg.Payload) > 0 {
			_ = json.Unmarshal(msg.Payload, &p)
		}
		targetID := p.ParticipantID
		if targetID == "" {
			c.sendError("BAD_REQUEST", "participant_id obrigatório para abaixar a mão")
			return
		}
		target, ok := h.clients[targetID]
		if !ok || target.role != RoleAluno {
			c.sendError("NOT_FOUND", "aluno não encontrado")
			return
		}
		target.handRaised = false
		target.handRaisedAt = time.Time{}
		log.Printf("hub[%s]: professor abaixou a mão do aluno %s (%s)", h.roomID, target.name, target.participantID)

		h.broadcastAll(TypeHandUpdated, HandUpdatedPayload{
			ParticipantID: target.participantID,
			Name:          target.name,
			StudentID:     target.studentID,
			Raised:        false,
		})
		h.broadcastParticipantsUpdate()
		return
	}

	// Se for o próprio aluno abaixando sua mão via lower-hand
	if c.role == RoleAluno {
		c.handRaised = false
		c.handRaisedAt = time.Time{}
		log.Printf("hub[%s]: aluno %s (%s) abaixou a própria mão", h.roomID, c.name, c.participantID)

		h.broadcastAll(TypeHandUpdated, HandUpdatedPayload{
			ParticipantID: c.participantID,
			Name:          c.name,
			StudentID:     c.studentID,
			Raised:        false,
		})
		h.broadcastParticipantsUpdate()
		return
	}

	c.sendError("FORBIDDEN", "operação não permitida")
}

func (h *Hub) onPinMessage(c *Client, msg WsMessage) {
	if c.role != RoleProfessor {
		c.sendError("FORBIDDEN", "apenas o professor pode fixar mensagens")
		return
	}

	var p PinMessageSendPayload
	if err := json.Unmarshal(msg.Payload, &p); err != nil || strings.TrimSpace(p.MessageID) == "" {
		c.sendError("INVALID_PAYLOAD", "payload de pin-message inválido")
		return
	}

	if !p.IsPrivate {
		if h.pinnedPublic == nil {
			h.pinnedPublic = make(map[string]bool)
		}
		if p.Pinned {
			if !h.pinnedPublic[p.MessageID] && len(h.pinnedPublic) >= maxPinnedMessages {
				c.sendError("PIN_LIMIT_REACHED", "limite máximo de 3 mensagens fixadas atingido")
				return
			}
			h.pinnedPublic[p.MessageID] = true
		} else {
			delete(h.pinnedPublic, p.MessageID)
		}

		for i := range h.chatHistory {
			if h.chatHistory[i].MessageID == p.MessageID {
				h.chatHistory[i].Pinned = p.Pinned
				break
			}
		}

		h.broadcastAll(TypeChatMessagePinned, ChatMessagePinnedPayload{
			MessageID: p.MessageID,
			Pinned:    p.Pinned,
			IsPrivate: false,
		})
		return
	}

	// Mensagem privada: escopo por conversa privada (target_id do aluno ou geral)
	if h.pinnedPrivate == nil {
		h.pinnedPrivate = make(map[string]map[string]bool)
	}
	scopeKey := p.TargetID
	if scopeKey == "" {
		scopeKey = "__private__"
	}
	if h.pinnedPrivate[scopeKey] == nil {
		h.pinnedPrivate[scopeKey] = make(map[string]bool)
	}

	if p.Pinned {
		if !h.pinnedPrivate[scopeKey][p.MessageID] && len(h.pinnedPrivate[scopeKey]) >= maxPinnedMessages {
			c.sendError("PIN_LIMIT_REACHED", "limite máximo de 3 mensagens fixadas atingido")
			return
		}
		h.pinnedPrivate[scopeKey][p.MessageID] = true
	} else {
		delete(h.pinnedPrivate[scopeKey], p.MessageID)
	}
	h.pinPrivate(p.TargetID, p.MessageID, p.Pinned)

	pinnedEvent := buildMsg(TypeChatMessagePinned, ChatMessagePinnedPayload{
		MessageID: p.MessageID,
		Pinned:    p.Pinned,
		IsPrivate: true,
		TargetID:  p.TargetID,
	})

	for _, client := range h.clients {
		if client.role == RoleProfessor || (p.TargetID != "" && client.participantID == p.TargetID) {
			client.safeSend(pinnedEvent)
		}
	}
}

// ── Broadcast helpers ─────────────────────────────────────────────────────────

func (h *Hub) broadcastAll(msgType string, payload any) {
	data := buildMsg(msgType, payload)
	for _, c := range h.clients {
		c.safeSend(data)
	}
}

func (h *Hub) broadcastExcept(excludeID, msgType string, payload any) {
	data := buildMsg(msgType, payload)
	for id, c := range h.clients {
		if id == excludeID {
			continue
		}
		c.safeSend(data)
	}
}

// hubNewID gera um ID hexadecimal para mensagens de chat.
func hubNewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("signaling: hubNewID: " + err.Error())
	}
	return hex.EncodeToString(b)
}
