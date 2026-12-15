package signaling

import (
	"errors"
	"fmt"
	"html"
	"sort"
	"strings"
	"time"

	"github.com/MateusARJ/MLAB/apps/backend/internal/chat"
	"golang.org/x/text/unicode/norm"
)

// Moderação pelo painel de diagnóstico (058, ADR 0013). As ações chegam ao hub como comandos executados na goroutine
// run() (RNF-5803); só ban e tranca são lidos de fora, pelo join, sob moderationMu.

// CloseRemovedByModerator é o close code do aluno removido ou banido pelo painel (058/RF-5820, RF-5822).
const (
	CloseRemovedByModerator       = 4003
	closeRemovedByModeratorReason = "Removed By Moderator"
)

// Mensagens do servidor ligadas à moderação (contracts/signaling-moderation.md).
const (
	TypeChatMessageDeleted = "chat-message-deleted"
	TypeChatMuted          = "chat-muted"
	TypeChatPaused         = "chat-paused"
	TypeModeratorNotice    = "moderator-notice"
)

// Códigos e textos de erro do chat moderado.
const (
	errCodeChatMuted  = "CHAT_MUTED"
	errCodeChatPaused = "CHAT_PAUSED"
	msgChatMuted      = "Você está silenciado pelo moderador da transmissão"
	msgChatPaused     = "O chat está pausado pelo moderador da transmissão"
)

// Erros das ações de moderação.
var (
	ErrRoomUnavailable     = errors.New("sala não encontrada")
	ErrParticipantNotFound = errors.New("participante não encontrado")
	ErrNotStudent          = errors.New("a ação vale só para alunos")
	ErrMessageNotFound     = errors.New("mensagem não encontrada")
	ErrEmptyBan            = errors.New("informe a matrícula ou o IP")
)

// ChatMessageDeletedPayload avisa que uma mensagem pública foi apagada.
type ChatMessageDeletedPayload struct {
	MessageID string `json:"message_id"`
}

// ChatMutedPayload avisa o aluno de que está (ou deixou de estar) silenciado. Until vazio = até a sala fechar.
type ChatMutedPayload struct {
	Muted bool   `json:"muted"`
	Until string `json:"until,omitempty"`
}

// ChatPausedPayload avisa que o chat dos alunos foi pausado ou retomado.
type ChatPausedPayload struct {
	Paused bool `json:"paused"`
}

// ModeratorNoticePayload traz o aviso fixado; texto vazio remove o aviso.
type ModeratorNoticePayload struct {
	Text string `json:"text"`
}

// AuditEntry é um evento que o hub informa para a auditoria do painel (058/RF-5817).
type AuditEntry struct {
	Kind      string // connect, disconnect, refused
	Actor     string // aluno ou professor
	Name      string
	StudentID string
	IP        string
	Detail    string
}

// ParticipantSnapshot é a cópia de um participante conectado, para o painel (058/RF-5814).
type ParticipantSnapshot struct {
	ParticipantID string
	Role          Role
	Name          string
	StudentID     string
	IP            string
	UserAgent     string
	ConnectedAt   time.Time
	Muted         bool
	MutedUntil    time.Time // zero com Muted = até a sala fechar
}

// HubSnapshot é a cópia do estado da sala, para o painel.
type HubSnapshot struct {
	Status           SessionStatus
	Participants     []ParticipantSnapshot
	Messages         []ChatRecvPayload
	BannedStudentIDs []string
	BannedIPs        []string
	Locked           bool
	ChatPaused       bool
	Notice           string
}

// moderationState fica no Hub. bannedStudents, bannedIPs e locked são escritos só na run(), sob moderationMu, e lidos
// pelo join; o restante é exclusivo da run().
type moderationState struct {
	bannedStudents map[string]bool // matrícula normalizada
	bannedIPs      map[string]bool
	locked         bool

	mutedUntil map[string]time.Time // muteKey (matrícula ou participante) → fim (zero = até a sala fechar)
	chatPaused bool
	notice     string
}

func newModerationState() moderationState {
	return moderationState{
		bannedStudents: map[string]bool{},
		bannedIPs:      map[string]bool{},
		mutedUntil:     map[string]time.Time{},
	}
}

// ── leitura de fora da run() ─────────────────────────────────────────────────

// JoinModeration informa se a matrícula ou o IP estão banidos e se a sala está trancada (058/RF-5822, RF-5825).
// Seguro para chamar de qualquer goroutine.
func (h *Hub) JoinModeration(studentID, ip string) (banned, locked bool) {
	h.moderationMu.RLock()
	defer h.moderationMu.RUnlock()
	key := normalizeStudentID(studentID)
	banned = (key != "" && h.mod.bannedStudents[key]) || (ip != "" && h.mod.bannedIPs[ip])
	return banned, h.mod.locked
}

// ── comandos ─────────────────────────────────────────────────────────────────

// exec executa fn na goroutine run() e espera o fim. Devolve false se o hub já terminou sem executar fn.
func (h *Hub) exec(fn func()) bool {
	if h.terminated() {
		return false
	}
	ran := make(chan struct{})
	select {
	case h.commands <- func() { fn(); close(ran) }:
	case <-h.done:
		return false
	}
	select {
	case <-ran:
		return true
	case <-h.done:
		select {
		case <-ran:
			return true
		default:
			return false
		}
	}
}

// Snapshot copia o estado da sala para o painel.
func (h *Hub) Snapshot() (HubSnapshot, error) {
	var snap HubSnapshot
	if !h.exec(func() { snap = h.snapshot() }) {
		return snap, ErrRoomUnavailable
	}
	return snap, nil
}

func (h *Hub) snapshot() HubSnapshot {
	now := time.Now()
	snap := HubSnapshot{
		Status:     h.status,
		Messages:   append([]ChatRecvPayload(nil), h.chatHistory...),
		ChatPaused: h.mod.chatPaused,
		Notice:     h.mod.notice,
	}
	for _, c := range h.clients {
		p := h.participantSnapshot(c)
		if p.Muted && !p.MutedUntil.IsZero() && !now.Before(p.MutedUntil) {
			p.Muted, p.MutedUntil = false, time.Time{}
		}
		snap.Participants = append(snap.Participants, p)
	}
	sort.Slice(snap.Participants, func(i, j int) bool {
		return snap.Participants[i].ConnectedAt.Before(snap.Participants[j].ConnectedAt)
	})
	h.moderationMu.RLock()
	for k := range h.mod.bannedStudents {
		snap.BannedStudentIDs = append(snap.BannedStudentIDs, k)
	}
	for ip := range h.mod.bannedIPs {
		snap.BannedIPs = append(snap.BannedIPs, ip)
	}
	snap.Locked = h.mod.locked
	h.moderationMu.RUnlock()
	sort.Strings(snap.BannedStudentIDs)
	sort.Strings(snap.BannedIPs)
	return snap
}

func (h *Hub) participantSnapshot(c *Client) ParticipantSnapshot {
	p := ParticipantSnapshot{
		ParticipantID: c.participantID,
		Role:          c.role,
		Name:          c.name,
		StudentID:     c.studentID,
		IP:            c.ip,
		UserAgent:     c.userAgent,
		ConnectedAt:   c.connectedAt,
	}
	if key := muteKey(c); key != "" {
		if until, ok := h.mod.mutedUntil[key]; ok {
			p.Muted, p.MutedUntil = true, until
		}
	}
	return p
}

// student devolve o aluno conectado com o participant_id, ou o erro da ação.
func (h *Hub) student(participantID string) (*Client, error) {
	c, ok := h.clients[participantID]
	if !ok {
		return nil, ErrParticipantNotFound
	}
	if c.role != RoleAluno {
		return nil, ErrNotStudent
	}
	return c, nil
}

// removeByModerator fecha a conexão do aluno com 4003 e o tira da sala na hora, avisando os demais como numa saída
// comum (058/RF-5820, RN-5804). O unregister que o readPump envia depois é ignorado.
func (h *Hub) removeByModerator(c *Client) {
	c.closeWithCode(CloseRemovedByModerator, closeRemovedByModeratorReason)
	h.onUnregister(c)
}

// Kick remove o aluno da sala.
func (h *Hub) Kick(participantID string) (ParticipantSnapshot, error) {
	var (
		p   ParticipantSnapshot
		err error
	)
	if !h.exec(func() {
		var c *Client
		if c, err = h.student(participantID); err != nil {
			return
		}
		p = h.participantSnapshot(c)
		h.removeByModerator(c)
	}) {
		return p, ErrRoomUnavailable
	}
	return p, err
}

// Ban bane a matrícula e/ou o IP até a sala fechar e remove os alunos conectados atingidos (058/RF-5821).
func (h *Hub) Ban(studentID, ip string) ([]ParticipantSnapshot, error) {
	key := normalizeStudentID(studentID)
	ip = strings.TrimSpace(ip)
	if key == "" && ip == "" {
		return nil, ErrEmptyBan
	}
	var removed []ParticipantSnapshot
	if !h.exec(func() {
		h.moderationMu.Lock()
		if key != "" {
			h.mod.bannedStudents[key] = true
		}
		if ip != "" {
			h.mod.bannedIPs[ip] = true
		}
		h.moderationMu.Unlock()
		for _, c := range h.clients {
			if c.role != RoleAluno {
				continue
			}
			if (key != "" && studentKey(c) == key) || (ip != "" && c.ip == ip) {
				removed = append(removed, h.participantSnapshot(c))
				h.removeByModerator(c)
			}
		}
	}) {
		return nil, ErrRoomUnavailable
	}
	return removed, nil
}

// Unban desfaz o banimento da matrícula e/ou do IP.
func (h *Hub) Unban(studentID, ip string) error {
	key := normalizeStudentID(studentID)
	ip = strings.TrimSpace(ip)
	if key == "" && ip == "" {
		return ErrEmptyBan
	}
	if !h.exec(func() {
		h.moderationMu.Lock()
		delete(h.mod.bannedStudents, key)
		delete(h.mod.bannedIPs, ip)
		h.moderationMu.Unlock()
	}) {
		return ErrRoomUnavailable
	}
	return nil
}

// muteKey é a chave do silêncio de um aluno: a matrícula normalizada ou, para quem entrou sem matrícula, o próprio
// participante (ADR 0016, 062/RF-6212), que só se repete na reconexão com o mesmo token. Vazia para o professor.
func muteKey(c *Client) string {
	if c.role != RoleAluno {
		return ""
	}
	if key := studentKey(c); key != "" {
		return key
	}
	return "participante:" + c.participantID
}

// Mute silencia o aluno no chat por d (0 = até a sala fechar). Vale pela matrícula, inclusive após reconectar
// (058/RF-5823); sem matrícula, só para o participante (062/RF-6212).
func (h *Hub) Mute(participantID string, d time.Duration) (ParticipantSnapshot, error) {
	var (
		p   ParticipantSnapshot
		err error
	)
	if !h.exec(func() {
		var c *Client
		if c, err = h.student(participantID); err != nil {
			return
		}
		var until time.Time
		if d > 0 {
			until = time.Now().Add(d).UTC()
		}
		key := muteKey(c)
		h.mod.mutedUntil[key] = until
		h.sendToStudent(key, TypeChatMuted, mutedPayload(until))
		p = h.participantSnapshot(c)
	}) {
		return p, ErrRoomUnavailable
	}
	return p, err
}

// Unmute desfaz o silêncio do aluno.
func (h *Hub) Unmute(participantID string) (ParticipantSnapshot, error) {
	var (
		p   ParticipantSnapshot
		err error
	)
	if !h.exec(func() {
		var c *Client
		if c, err = h.student(participantID); err != nil {
			return
		}
		key := muteKey(c)
		delete(h.mod.mutedUntil, key)
		h.sendToStudent(key, TypeChatMuted, ChatMutedPayload{Muted: false})
		p = h.participantSnapshot(c)
	}) {
		return p, ErrRoomUnavailable
	}
	return p, err
}

func mutedPayload(until time.Time) ChatMutedPayload {
	p := ChatMutedPayload{Muted: true}
	if !until.IsZero() {
		p.Until = until.Format(time.RFC3339)
	}
	return p
}

// sendToStudent envia a mensagem aos alunos conectados com a chave de silêncio informada. Chave vazia não alcança
// ninguém (062/RF-6212).
func (h *Hub) sendToStudent(key, msgType string, payload any) {
	if key == "" {
		return
	}
	for _, c := range h.clients {
		if muteKey(c) == key {
			c.sendJSON(msgType, payload)
		}
	}
}

// isMuted informa se a chave (matrícula ou participante) está silenciada agora, limpando o silêncio vencido. Só na run().
func (h *Hub) isMuted(key string) bool {
	until, ok := h.mod.mutedUntil[key]
	if !ok {
		return false
	}
	if until.IsZero() || time.Now().Before(until) {
		return true
	}
	delete(h.mod.mutedUntil, key)
	return false
}

// DeleteMessage apaga uma mensagem pública: o histórico guarda só o marcador `deleted`, sem o conteúdo, a fixação cai
// e todos recebem chat-message-deleted (058/RF-5824). Devolve a mensagem como era, para a auditoria.
func (h *Hub) DeleteMessage(messageID string) (ChatRecvPayload, error) {
	var (
		orig ChatRecvPayload
		err  = ErrMessageNotFound
	)
	if !h.exec(func() {
		for i := range h.chatHistory {
			m := &h.chatHistory[i]
			if m.MessageID != messageID || m.Deleted {
				continue
			}
			orig = *m
			m.Content, m.Pinned, m.Deleted = "", false, true
			delete(h.pinnedPublic, messageID)
			h.broadcastAll(TypeChatMessageDeleted, ChatMessageDeletedPayload{MessageID: messageID})
			err = nil
			return
		}
	}) {
		return orig, ErrRoomUnavailable
	}
	return orig, err
}

// SetLocked tranca ou destranca novas entradas (058/RF-5825).
func (h *Hub) SetLocked(locked bool) error {
	if !h.exec(func() {
		h.moderationMu.Lock()
		h.mod.locked = locked
		h.moderationMu.Unlock()
	}) {
		return ErrRoomUnavailable
	}
	return nil
}

// SetChatPaused pausa ou retoma o chat dos alunos (058/RF-5826).
func (h *Hub) SetChatPaused(paused bool) error {
	if !h.exec(func() {
		h.mod.chatPaused = paused
		h.broadcastAll(TypeChatPaused, ChatPausedPayload{Paused: paused})
	}) {
		return ErrRoomUnavailable
	}
	return nil
}

// SetNotice publica ou remove (texto vazio) o aviso fixado, com a mesma sanitização do chat (058/RF-5827). Devolve o
// texto publicado.
func (h *Hub) SetNotice(text string) (string, error) {
	clean := sanitizeChatText(text)
	if !h.exec(func() {
		h.mod.notice = clean
		h.broadcastAll(TypeModeratorNotice, ModeratorNoticePayload{Text: clean})
	}) {
		return "", ErrRoomUnavailable
	}
	return clean, nil
}

// sanitizeChatText aplica ao texto a mesma limpeza das mensagens do chat: UTF-8 válido, NFC, máscara de palavrões e
// escape de HTML.
func sanitizeChatText(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	clean := norm.NFC.String(strings.ToValidUTF8(trimmed, ""))
	return html.EscapeString(chat.MaskProfanity(clean))
}

// ── ganchos do registro, do desregistro e do chat ───────────────────────────

// refuseBanned recusa com 4003 o aluno banido que tenta registrar (ex.: token antigo). Só na run().
func (h *Hub) refuseBanned(c *Client) bool {
	if c.role != RoleAluno {
		return false
	}
	if banned, _ := h.JoinModeration(c.studentID, c.ip); !banned {
		return false
	}
	h.audit(c, "refused", "aluno banido")
	c.closeWithCode(CloseRemovedByModerator, closeRemovedByModeratorReason)
	return true
}

// sendModerationState envia ao recém-registrado o chat pausado, o aviso e o próprio silêncio. Só na run().
func (h *Hub) sendModerationState(c *Client) {
	if h.mod.chatPaused {
		c.sendJSON(TypeChatPaused, ChatPausedPayload{Paused: true})
	}
	if h.mod.notice != "" {
		c.sendJSON(TypeModeratorNotice, ModeratorNoticePayload{Text: h.mod.notice})
	}
	if key := muteKey(c); key != "" && h.isMuted(key) {
		c.sendJSON(TypeChatMuted, mutedPayload(h.mod.mutedUntil[key]))
	}
}

// chatBlocked aplica a pausa e o silêncio a uma mensagem de aluno. Só na run().
func (h *Hub) chatBlocked(c *Client) bool {
	if c.role != RoleAluno {
		return false
	}
	if h.mod.chatPaused {
		c.sendError(errCodeChatPaused, msgChatPaused)
		return true
	}
	if h.isMuted(muteKey(c)) {
		c.sendError(errCodeChatMuted, msgChatMuted)
		return true
	}
	return false
}

// leaveDetail é o motivo da saída do participante: a ação do servidor que fechou a conexão ou, sem ela, o que o
// readPump observou (058/RF-5839). Só na run().
func leaveDetail(c *Client) string {
	c.sendMu.Lock()
	code := c.closeCode
	c.sendMu.Unlock()
	switch code {
	case CloseRemovedByModerator:
		return fmt.Sprintf("%s (código %d)", reasonRemoved, code)
	case CloseDuplicateSession:
		return fmt.Sprintf("%s (código %d)", reasonReplaced, code)
	}
	if c.leaveReason != "" {
		return c.leaveReason
	}
	return reasonInterrupted
}

func (h *Hub) audit(c *Client, kind, detail string) {
	if h.onAudit == nil {
		return
	}
	h.onAudit(h.roomID, AuditEntry{
		Kind:      kind,
		Actor:     string(c.role),
		Name:      c.name,
		StudentID: c.studentID,
		IP:        c.ip,
		Detail:    detail,
	})
}

// ── ações por sala, chamadas pelo painel ───────────────────────────────────────
// Ações do painel de diagnóstico por sala (058). O painel chama estes métodos; cada um encontra (ou cria, para a sala
// que ainda não tem conexões) o hub e executa a ação na goroutine dele.

// moderationHub devolve o hub da sala para uma ação. Sala ausente, encerrada ou com a sessão encerrada →
// ErrRoomUnavailable.
func (h *Handler) moderationHub(roomID string) (*Hub, error) {
	hub, ok := h.getOrCreateHub(roomID)
	if !ok {
		return nil, ErrRoomUnavailable
	}
	return hub, nil
}

// RoomSnapshot copia o estado da sala. Sala ativa ainda sem hub devolve um estado vazio, sem criar hub.
func (h *Handler) RoomSnapshot(roomID string) (HubSnapshot, error) {
	hub := h.GetHub(roomID)
	if hub == nil {
		return HubSnapshot{Status: SessionWaiting}, nil
	}
	return hub.Snapshot()
}

// JoinModeration informa ao join se a matrícula ou o IP estão banidos e se a sala está trancada (058/RF-5822,
// RF-5825). Sala sem hub não tem moderação.
func (h *Handler) JoinModeration(roomID, studentID, ip string) (banned, locked bool) {
	hub := h.GetHub(roomID)
	if hub == nil {
		return false, false
	}
	return hub.JoinModeration(studentID, ip)
}

// Kick remove o aluno da sala com 4003.
func (h *Handler) Kick(roomID, participantID string) (ParticipantSnapshot, error) {
	hub, err := h.moderationHub(roomID)
	if err != nil {
		return ParticipantSnapshot{}, err
	}
	return hub.Kick(participantID)
}

// Ban bane a matrícula e/ou o IP e devolve os alunos removidos.
func (h *Handler) Ban(roomID, studentID, ip string) ([]ParticipantSnapshot, error) {
	hub, err := h.moderationHub(roomID)
	if err != nil {
		return nil, err
	}
	return hub.Ban(studentID, ip)
}

// Unban desfaz o banimento.
func (h *Handler) Unban(roomID, studentID, ip string) error {
	hub, err := h.moderationHub(roomID)
	if err != nil {
		return err
	}
	return hub.Unban(studentID, ip)
}

// Mute silencia o aluno por d (0 = até a sala fechar).
func (h *Handler) Mute(roomID, participantID string, d time.Duration) (ParticipantSnapshot, error) {
	hub, err := h.moderationHub(roomID)
	if err != nil {
		return ParticipantSnapshot{}, err
	}
	return hub.Mute(participantID, d)
}

// Unmute desfaz o silêncio.
func (h *Handler) Unmute(roomID, participantID string) (ParticipantSnapshot, error) {
	hub, err := h.moderationHub(roomID)
	if err != nil {
		return ParticipantSnapshot{}, err
	}
	return hub.Unmute(participantID)
}

// DeleteMessage apaga uma mensagem pública.
func (h *Handler) DeleteMessage(roomID, messageID string) (ChatRecvPayload, error) {
	hub, err := h.moderationHub(roomID)
	if err != nil {
		return ChatRecvPayload{}, err
	}
	return hub.DeleteMessage(messageID)
}

// SetLocked tranca ou destranca a sala.
func (h *Handler) SetLocked(roomID string, locked bool) error {
	hub, err := h.moderationHub(roomID)
	if err != nil {
		return err
	}
	return hub.SetLocked(locked)
}

// SetChatPaused pausa ou retoma o chat dos alunos.
func (h *Handler) SetChatPaused(roomID string, paused bool) error {
	hub, err := h.moderationHub(roomID)
	if err != nil {
		return err
	}
	return hub.SetChatPaused(paused)
}

// SetNotice publica ou remove o aviso e devolve o texto publicado.
func (h *Handler) SetNotice(roomID, text string) (string, error) {
	hub, err := h.moderationHub(roomID)
	if err != nil {
		return "", err
	}
	return hub.SetNotice(text)
}
