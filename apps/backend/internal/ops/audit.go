package ops

import (
	"sync"
	"time"
)

// auditPerRoom é quantos eventos de auditoria ficam por sala (RF-5817).
const auditPerRoom = 2000

// Tipos de evento da auditoria (contracts/ops-api.md).
const (
	AuditJoin       = "join"
	AuditConnect    = "connect"
	AuditDisconnect = "disconnect"
	AuditRefused    = "refused"
	AuditKick       = "kick"
	AuditBan        = "ban"
	AuditUnban      = "unban"
	AuditMute       = "mute"
	AuditUnmute     = "unmute"
	AuditDelete     = "delete"
	AuditLock       = "lock"
	AuditUnlock     = "unlock"
	AuditPause      = "pause"
	AuditResume     = "resume"
	AuditNotice     = "notice"
)

// AuditEvent é um evento da linha do tempo da sala.
type AuditEvent struct {
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	Actor     string    `json:"actor"` // aluno, professor ou ops
	Name      string    `json:"name,omitempty"`
	StudentID string    `json:"student_id,omitempty"`
	IP        string    `json:"ip,omitempty"`
	Detail    string    `json:"detail,omitempty"`
}

// Audit guarda a auditoria em memória, por sala, descartada quando a sala fecha (RF-5817, RNF-5806).
type Audit struct {
	now func() time.Time

	mu    sync.Mutex
	rooms map[string]*auditRing
}

type auditRing struct {
	events []AuditEvent
	start  int
}

// NewAudit cria a auditoria; now permite controlar o relógio nos testes (nil = time.Now).
func NewAudit(now func() time.Time) *Audit {
	if now == nil {
		now = time.Now
	}
	return &Audit{now: now, rooms: map[string]*auditRing{}}
}

// Record grava um evento; At vazio recebe a hora atual em UTC.
func (a *Audit) Record(roomID string, e AuditEvent) {
	if roomID == "" {
		return
	}
	if e.At.IsZero() {
		e.At = a.now().UTC()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.rooms[roomID]
	if r == nil {
		r = &auditRing{}
		a.rooms[roomID] = r
	}
	if len(r.events) < auditPerRoom {
		r.events = append(r.events, e)
		return
	}
	r.events[r.start] = e
	r.start = (r.start + 1) % auditPerRoom
}

// Events devolve uma cópia dos eventos da sala, do mais antigo ao mais novo.
func (a *Audit) Events(roomID string) []AuditEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.rooms[roomID]
	if r == nil {
		return []AuditEvent{}
	}
	n := len(r.events)
	out := make([]AuditEvent, n)
	for i := 0; i < n; i++ {
		out[i] = r.events[(r.start+i)%n]
	}
	return out
}

// Drop descarta a auditoria da sala.
func (a *Audit) Drop(roomID string) {
	a.mu.Lock()
	delete(a.rooms, roomID)
	a.mu.Unlock()
}
