package ops

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MateusARJ/MLAB/apps/backend/internal/room"
	"github.com/MateusARJ/MLAB/apps/backend/internal/signaling"
	"github.com/MateusARJ/MLAB/apps/backend/internal/webrtc"
)

// Moderator é o que o painel usa do hub de sinalização (implementado por signaling.Handler).
type Moderator interface {
	RoomSnapshot(roomID string) (signaling.HubSnapshot, error)
	Kick(roomID, participantID string) (signaling.ParticipantSnapshot, error)
	Ban(roomID, studentID, ip string) ([]signaling.ParticipantSnapshot, error)
	Unban(roomID, studentID, ip string) error
	Mute(roomID, participantID string, d time.Duration) (signaling.ParticipantSnapshot, error)
	Unmute(roomID, participantID string) (signaling.ParticipantSnapshot, error)
	DeleteMessage(roomID, messageID string) (signaling.ChatRecvPayload, error)
	SetLocked(roomID string, locked bool) error
	SetChatPaused(roomID string, paused bool) error
	SetNotice(roomID, text string) (string, error)
}

// Metrics é o que o painel usa da SFU (implementado por webrtc.SFUService).
type Metrics interface {
	SubscriberStats(roomID string) map[string]webrtc.SubscriberStats
	CloseSubscriber(roomID, subscriberID string)
}

// RoomLister é o que o painel usa do store de salas.
type RoomLister interface {
	ListActiveRooms(ctx context.Context) ([]room.Room, error)
	GetRoomByID(ctx context.Context, roomID string) (*room.Room, error)
}

// maxNoticeRunes é o tamanho máximo do aviso (RF-5827).
const maxNoticeRunes = 300

// Service implementa as rotas autenticadas do painel (contracts/ops-api.md).
type Service struct {
	rooms   RoomLister
	mod     Moderator
	metrics Metrics
	audit   *Audit
	logs    *LogBuffer
	appLog  string // mlab-main.log do app do professor (MLAB_APP_LOG_FILE — RF-5836)
	now     func() time.Time
}

// NewService cria o serviço. metrics e logs podem ser nil.
func NewService(rooms RoomLister, mod Moderator, metrics Metrics, audit *Audit, logs *LogBuffer) *Service {
	if audit == nil {
		audit = NewAudit(nil)
	}
	return &Service{rooms: rooms, mod: mod, metrics: metrics, audit: audit, logs: logs, now: time.Now}
}

// SetAppLogFile define o arquivo de log do app do professor mostrado no painel (RF-5836).
func (s *Service) SetAppLogFile(path string) { s.appLog = path }

// Audit devolve a auditoria usada pelo serviço, para ligar os eventos do join e do hub.
func (s *Service) Audit() *Audit { return s.audit }

// Handler devolve as rotas, com os caminhos sem o prefixo do painel.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/rooms", s.listRooms)
	mux.HandleFunc("GET /api/rooms/{roomId}", s.roomDetail)
	mux.HandleFunc("GET /api/rooms/{roomId}/audit", s.roomAudit)
	mux.HandleFunc("GET /api/rooms/{roomId}/export", s.export)
	mux.HandleFunc("GET /api/logs", s.logLines)
	mux.HandleFunc("GET /api/logs/export", s.exportLog)
	mux.HandleFunc("POST /api/rooms/{roomId}/participants/{pid}/kick", s.kick)
	mux.HandleFunc("POST /api/rooms/{roomId}/participants/{pid}/mute", s.mute)
	mux.HandleFunc("DELETE /api/rooms/{roomId}/participants/{pid}/mute", s.unmute)
	mux.HandleFunc("POST /api/rooms/{roomId}/bans", s.ban)
	mux.HandleFunc("DELETE /api/rooms/{roomId}/bans", s.unban)
	mux.HandleFunc("DELETE /api/rooms/{roomId}/messages/{messageId}", s.deleteMessage)
	mux.HandleFunc("POST /api/rooms/{roomId}/lock", s.lock)
	mux.HandleFunc("POST /api/rooms/{roomId}/chat-pause", s.chatPause)
	mux.HandleFunc("POST /api/rooms/{roomId}/notice", s.notice)
	return mux
}

// ── DTOs ──────────────────────────────────────────────────────────────────────

type roomDTO struct {
	RoomID            string `json:"room_id"`
	Title             string `json:"title"`
	ProfessorName     string `json:"professor_name"`
	Status            string `json:"status"`
	CreatedAt         string `json:"created_at"`
	StudentsConnected int    `json:"students_connected"`
	Locked            bool   `json:"locked"`
	ChatPaused        bool   `json:"chat_paused"`
	Notice            string `json:"notice"`
}

type participantDTO struct {
	ParticipantID string                  `json:"participant_id"`
	Role          string                  `json:"role"`
	Name          string                  `json:"name"`
	StudentID     string                  `json:"student_id"`
	IP            string                  `json:"ip"`
	UserAgent     string                  `json:"user_agent"`
	Browser       string                  `json:"browser"`
	OS            string                  `json:"os"`
	ConnectedAt   string                  `json:"connected_at"`
	Muted         bool                    `json:"muted"`
	MutedUntil    string                  `json:"muted_until"`
	Metrics       *webrtc.SubscriberStats `json:"metrics"`
}

type messageDTO struct {
	MessageID string `json:"message_id"`
	Name      string `json:"name"`
	StudentID string `json:"student_id"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	SentAt    string `json:"sent_at"`
	Pinned    bool   `json:"pinned"`
	Deleted   bool   `json:"deleted"`
}

type bansDTO struct {
	StudentIDs []string `json:"student_ids"`
	IPs        []string `json:"ips"`
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func roomInfo(r room.Room, snap signaling.HubSnapshot) roomDTO {
	status := string(r.Status)
	if snap.Status != "" && snap.Status != signaling.SessionWaiting {
		status = string(snap.Status)
	}
	students := 0
	for _, p := range snap.Participants {
		if p.Role == signaling.RoleAluno {
			students++
		}
	}
	return roomDTO{
		RoomID:            r.ID,
		Title:             r.Title,
		ProfessorName:     r.ProfessorName,
		Status:            status,
		CreatedAt:         fmtTime(r.CreatedAt),
		StudentsConnected: students,
		Locked:            snap.Locked,
		ChatPaused:        snap.ChatPaused,
		Notice:            snap.Notice,
	}
}

// ── visão ─────────────────────────────────────────────────────────────────────

func (s *Service) listRooms(w http.ResponseWriter, r *http.Request) {
	rooms, err := s.rooms.ListActiveRooms(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erro ao listar salas"})
		return
	}
	out := make([]roomDTO, 0, len(rooms))
	for _, rm := range rooms {
		snap, err := s.mod.RoomSnapshot(rm.ID)
		if err != nil {
			continue
		}
		d := roomInfo(rm, snap)
		d.Notice = ""
		out = append(out, d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": out})
}

// activeRoom devolve a sala ativa do caminho, ou responde 404.
func (s *Service) activeRoom(w http.ResponseWriter, r *http.Request) (*room.Room, bool) {
	rm, err := s.rooms.GetRoomByID(r.Context(), r.PathValue("roomId"))
	if err != nil || rm.Status == room.StatusClosed {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "sala não encontrada"})
		return nil, false
	}
	return rm, true
}

func (s *Service) snapshot(w http.ResponseWriter, roomID string) (signaling.HubSnapshot, bool) {
	snap, err := s.mod.RoomSnapshot(roomID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "sala não encontrada"})
		return snap, false
	}
	return snap, true
}

func (s *Service) roomDetail(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	snap, ok := s.snapshot(w, rm.ID)
	if !ok {
		return
	}
	var stats map[string]webrtc.SubscriberStats
	if s.metrics != nil {
		stats = s.metrics.SubscriberStats(rm.ID)
	}
	participants := make([]participantDTO, 0, len(snap.Participants))
	for _, p := range snap.Participants {
		browser, osName := ParseUserAgent(p.UserAgent)
		d := participantDTO{
			ParticipantID: p.ParticipantID,
			Role:          string(p.Role),
			Name:          p.Name,
			StudentID:     p.StudentID,
			IP:            p.IP,
			UserAgent:     p.UserAgent,
			Browser:       browser,
			OS:            osName,
			ConnectedAt:   fmtTime(p.ConnectedAt),
			Muted:         p.Muted,
			MutedUntil:    fmtTime(p.MutedUntil),
		}
		if st, ok := stats[p.ParticipantID]; ok {
			st := st
			d.Metrics = &st
		}
		participants = append(participants, d)
	}
	messages := make([]messageDTO, 0, len(snap.Messages))
	for _, m := range snap.Messages {
		messages = append(messages, messageDTO{
			MessageID: m.MessageID,
			Name:      m.Name,
			StudentID: m.StudentID,
			Role:      string(m.Role),
			Content:   m.Content,
			SentAt:    m.SentAt,
			Pinned:    m.Pinned,
			Deleted:   m.Deleted,
		})
	}
	bans := bansDTO{StudentIDs: snap.BannedStudentIDs, IPs: snap.BannedIPs}
	if bans.StudentIDs == nil {
		bans.StudentIDs = []string{}
	}
	if bans.IPs == nil {
		bans.IPs = []string{}
	}
	info := roomInfo(*rm, snap)
	writeJSON(w, http.StatusOK, map[string]any{
		"room":         info,
		"participants": participants,
		"messages":     messages,
		"bans":         bans,
	})
}

func (s *Service) roomAudit(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": s.audit.Events(rm.ID)})
}

// readLog lê a fonte pedida: "backend" (padrão) ou "app". ok=false com fonte inválida.
func (s *Service) readLog(source string, after uint64) (lines []LogLine, last uint64, ok bool) {
	switch source {
	case "", "backend":
		if s.logs == nil {
			return []LogLine{}, 0, true
		}
		lines, last = s.logs.Lines(after)
		return lines, last, true
	case "app":
		lines, last = ReadAppLog(s.appLog, after)
		return lines, last, true
	default:
		return nil, 0, false
	}
}

func (s *Service) logLines(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	lines, last, ok := s.readLog(r.URL.Query().Get("source"), after)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "use source=backend|app"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines, "last": last})
}

// exportLog baixa o log da fonte pedida em texto (RF-5838).
func (s *Service) exportLog(w http.ResponseWriter, r *http.Request) {
	source := r.URL.Query().Get("source")
	if source == "" {
		source = "backend"
	}
	lines, _, ok := s.readLog(source, 0)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "use source=backend|app"})
		return
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.Text)
		b.WriteString("\n")
	}
	filename := fmt.Sprintf("log-%s-%s.txt", source, s.now().Format("20060102-1504"))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(b.String()))
}

// ── moderação ─────────────────────────────────────────────────────────────────

// record grava a ação do painel na auditoria e no log (RF-5828), sem dados de credencial.
func (s *Service) record(roomID, kind, name, studentID, ip, detail string) {
	s.audit.Record(roomID, AuditEvent{Kind: kind, Actor: "ops", Name: name, StudentID: studentID, IP: ip, Detail: detail})
	target := strings.TrimSpace(strings.Join([]string{name, studentID, ip}, " "))
	log.Printf("[ops] sala %s: %s %s", roomID, kind, target)
}

// moderationError traduz os erros do hub para o contrato.
func moderationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, signaling.ErrRoomUnavailable):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "sala não encontrada"})
	case errors.Is(err, signaling.ErrParticipantNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "participante não encontrado"})
	case errors.Is(err, signaling.ErrMessageNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mensagem não encontrada"})
	case errors.Is(err, signaling.ErrNotStudent), errors.Is(err, signaling.ErrEmptyBan):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erro ao aplicar a ação"})
	}
}

func (s *Service) closeMedia(roomID string, ps ...signaling.ParticipantSnapshot) {
	if s.metrics == nil {
		return
	}
	for _, p := range ps {
		s.metrics.CloseSubscriber(roomID, p.ParticipantID)
	}
}

type kickRequest struct {
	Ban bool `json:"ban"`
}

func (s *Service) kick(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	var req kickRequest
	if r.ContentLength != 0 && !decodeJSON(w, r, &req) {
		return
	}
	p, err := s.mod.Kick(rm.ID, r.PathValue("pid"))
	if err != nil {
		moderationError(w, err)
		return
	}
	s.closeMedia(rm.ID, p)
	s.record(rm.ID, AuditKick, p.Name, p.StudentID, p.IP, "")
	if req.Ban {
		// Aluno sem matrícula é banido pelo IP (ADR 0016, 062/RF-6209).
		banIP, detail := "", "matrícula"
		if strings.TrimSpace(p.StudentID) == "" {
			banIP, detail = p.IP, "IP"
		}
		removed, err := s.mod.Ban(rm.ID, p.StudentID, banIP)
		if err != nil {
			moderationError(w, err)
			return
		}
		s.closeMedia(rm.ID, removed...)
		s.record(rm.ID, AuditBan, p.Name, p.StudentID, banIP, detail)
	}
	w.WriteHeader(http.StatusNoContent)
}

type banRequest struct {
	StudentID string `json:"student_id"`
	IP        string `json:"ip"`
}

func (s *Service) ban(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	var req banRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	removed, err := s.mod.Ban(rm.ID, req.StudentID, req.IP)
	if err != nil {
		moderationError(w, err)
		return
	}
	s.closeMedia(rm.ID, removed...)
	s.record(rm.ID, AuditBan, "", strings.ToUpper(strings.TrimSpace(req.StudentID)), strings.TrimSpace(req.IP),
		fmt.Sprintf("%d removido(s)", len(removed)))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) unban(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	var req banRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.mod.Unban(rm.ID, req.StudentID, req.IP); err != nil {
		moderationError(w, err)
		return
	}
	s.record(rm.ID, AuditUnban, "", strings.ToUpper(strings.TrimSpace(req.StudentID)), strings.TrimSpace(req.IP), "")
	w.WriteHeader(http.StatusNoContent)
}

type muteRequest struct {
	Minutes *int `json:"minutes"`
}

func (s *Service) mute(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	var req muteRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Minutes == nil || (*req.Minutes != 0 && *req.Minutes != 5 && *req.Minutes != 15 && *req.Minutes != 60) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "minutes deve ser 0, 5, 15 ou 60"})
		return
	}
	p, err := s.mod.Mute(rm.ID, r.PathValue("pid"), time.Duration(*req.Minutes)*time.Minute)
	if err != nil {
		moderationError(w, err)
		return
	}
	detail := "até a sala fechar"
	if *req.Minutes > 0 {
		detail = fmt.Sprintf("%d min", *req.Minutes)
	}
	s.record(rm.ID, AuditMute, p.Name, p.StudentID, p.IP, detail)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) unmute(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	p, err := s.mod.Unmute(rm.ID, r.PathValue("pid"))
	if err != nil {
		moderationError(w, err)
		return
	}
	s.record(rm.ID, AuditUnmute, p.Name, p.StudentID, p.IP, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) deleteMessage(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	m, err := s.mod.DeleteMessage(rm.ID, r.PathValue("messageId"))
	if err != nil {
		moderationError(w, err)
		return
	}
	s.record(rm.ID, AuditDelete, m.Name, m.StudentID, "", excerpt(m.Content, 80))
	w.WriteHeader(http.StatusNoContent)
}

func excerpt(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

type flagRequest struct {
	Locked *bool `json:"locked"`
	Paused *bool `json:"paused"`
}

func (s *Service) lock(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	var req flagRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Locked == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "informe locked"})
		return
	}
	if err := s.mod.SetLocked(rm.ID, *req.Locked); err != nil {
		moderationError(w, err)
		return
	}
	kind := AuditUnlock
	if *req.Locked {
		kind = AuditLock
	}
	s.record(rm.ID, kind, "", "", "", "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) chatPause(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	var req flagRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Paused == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "informe paused"})
		return
	}
	if err := s.mod.SetChatPaused(rm.ID, *req.Paused); err != nil {
		moderationError(w, err)
		return
	}
	kind := AuditResume
	if *req.Paused {
		kind = AuditPause
	}
	s.record(rm.ID, kind, "", "", "", "")
	w.WriteHeader(http.StatusNoContent)
}

type noticeRequest struct {
	Text string `json:"text"`
}

func (s *Service) notice(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	var req noticeRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Text)) > maxNoticeRunes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "o aviso deve ter até 300 caracteres"})
		return
	}
	text, err := s.mod.SetNotice(rm.ID, req.Text)
	if err != nil {
		moderationError(w, err)
		return
	}
	detail := "aviso removido"
	if text != "" {
		detail = excerpt(text, 80)
	}
	s.record(rm.ID, AuditNotice, "", "", "", detail)
	w.WriteHeader(http.StatusNoContent)
}
