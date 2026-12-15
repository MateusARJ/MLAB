package ops

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MateusARJ/MLAB/apps/backend/internal/room"
	"github.com/MateusARJ/MLAB/apps/backend/internal/signaling"
	"github.com/MateusARJ/MLAB/apps/backend/internal/webrtc"
)

type fakeModerator struct {
	snap   signaling.HubSnapshot
	calls  []string
	err    error
	banned []signaling.ParticipantSnapshot
}

func (f *fakeModerator) call(s string) { f.calls = append(f.calls, s) }

func (f *fakeModerator) RoomSnapshot(string) (signaling.HubSnapshot, error) { return f.snap, nil }
func (f *fakeModerator) Kick(_, pid string) (signaling.ParticipantSnapshot, error) {
	f.call("kick " + pid)
	if f.err != nil {
		return signaling.ParticipantSnapshot{}, f.err
	}
	if pid == "c1" { // convidado sem matrícula (062)
		return signaling.ParticipantSnapshot{ParticipantID: pid, Name: "Convidada", IP: "10.0.0.7"}, nil
	}
	return signaling.ParticipantSnapshot{ParticipantID: pid, Name: "Ana", StudentID: "2025116TADS0001", IP: "10.0.0.1"}, nil
}
func (f *fakeModerator) Ban(_, sid, ip string) ([]signaling.ParticipantSnapshot, error) {
	f.call("ban " + sid + "|" + ip)
	if sid == "" && ip == "" {
		return nil, signaling.ErrEmptyBan
	}
	return f.banned, nil
}
func (f *fakeModerator) Unban(_, sid, ip string) error { f.call("unban " + sid + "|" + ip); return nil }
func (f *fakeModerator) Mute(_, pid string, d time.Duration) (signaling.ParticipantSnapshot, error) {
	f.call("mute " + pid + " " + d.String())
	return signaling.ParticipantSnapshot{ParticipantID: pid}, f.err
}
func (f *fakeModerator) Unmute(_, pid string) (signaling.ParticipantSnapshot, error) {
	f.call("unmute " + pid)
	return signaling.ParticipantSnapshot{ParticipantID: pid}, nil
}
func (f *fakeModerator) DeleteMessage(_, mid string) (signaling.ChatRecvPayload, error) {
	f.call("delete " + mid)
	if mid == "nao-existe" {
		return signaling.ChatRecvPayload{}, signaling.ErrMessageNotFound
	}
	return signaling.ChatRecvPayload{MessageID: mid, Name: "Ana", Content: "texto"}, nil
}
func (f *fakeModerator) SetLocked(_ string, b bool) error {
	f.call("lock " + map[bool]string{true: "on", false: "off"}[b])
	return nil
}
func (f *fakeModerator) SetChatPaused(_ string, b bool) error {
	f.call("pause " + map[bool]string{true: "on", false: "off"}[b])
	return nil
}
func (f *fakeModerator) SetNotice(_, text string) (string, error) {
	f.call("notice " + text)
	return strings.TrimSpace(text), nil
}

type fakeMetrics struct{ closed []string }

func (m *fakeMetrics) SubscriberStats(string) map[string]webrtc.SubscriberStats {
	return map[string]webrtc.SubscriberStats{"a1": {ConnectionState: "connected", RTTMs: 4, BitrateKbps: 2800, PacketLoss: 0.01, Layer: "h", LayerReason: "loss"}}
}
func (m *fakeMetrics) CloseSubscriber(_, sid string) { m.closed = append(m.closed, sid) }

type svcEnv struct {
	mod     *fakeModerator
	metrics *fakeMetrics
	svc     *Service
	h       http.Handler
}

func newSvcEnv(t *testing.T) *svcEnv {
	t.Helper()
	store := room.NewInMemoryStore()
	ctx := context.Background()
	_ = store.CreateRoom(ctx, &room.Room{ID: "sala", Slug: "sala", Title: "Algoritmos", ProfessorName: "Prof", Status: room.StatusPublishing, MaxParticipants: 50, CreatedAt: time.Now()})
	_ = store.CreateRoom(ctx, &room.Room{ID: "fechada", Slug: "fechada", Status: room.StatusClosed, MaxParticipants: 50, CreatedAt: time.Now()})
	now := time.Now().UTC()
	mod := &fakeModerator{snap: signaling.HubSnapshot{
		Status: signaling.SessionPublishing,
		Participants: []signaling.ParticipantSnapshot{
			{ParticipantID: "prof", Role: signaling.RoleProfessor, Name: "Prof", ConnectedAt: now},
			{ParticipantID: "a1", Role: signaling.RoleAluno, Name: "Ana", StudentID: "2025116TADS0001", IP: "10.0.0.1",
				UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", ConnectedAt: now, Muted: true},
		},
		Messages: []signaling.ChatRecvPayload{
			{MessageID: "m1", Name: "Ana", StudentID: "2025116TADS0001", Role: signaling.RoleAluno, Content: "=SOMA(1;2) &amp; oi", SentAt: "2026-12-04T10:00:00Z"},
			{MessageID: "m2", Name: "Ana", Role: signaling.RoleAluno, Deleted: true, SentAt: "2026-12-04T10:01:00Z"},
		},
		Locked: true,
	}}
	metrics := &fakeMetrics{}
	svc := NewService(store, mod, metrics, nil, NewLogBuffer())
	return &svcEnv{mod: mod, metrics: metrics, svc: svc, h: svc.Handler()}
}

func (e *svcEnv) do(method, target string, body any) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, rd)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func TestService_ListaEDetalhe(t *testing.T) {
	e := newSvcEnv(t)
	rec := e.do("GET", "/api/rooms", nil)
	var list struct {
		Rooms []map[string]any `json:"rooms"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Rooms) != 1 || list.Rooms[0]["room_id"] != "sala" ||
		list.Rooms[0]["students_connected"].(float64) != 1 || list.Rooms[0]["locked"] != true {
		t.Fatalf("lista = %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do("GET", "/api/rooms/sala", nil)
	var det struct {
		Participants []participantDTO `json:"participants"`
		Messages     []messageDTO     `json:"messages"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &det)
	if rec.Code != 200 || len(det.Participants) != 2 || len(det.Messages) != 2 {
		t.Fatalf("detalhe = %d %s", rec.Code, rec.Body.String())
	}
	a := det.Participants[1]
	if a.Browser != "Chrome 131" || a.OS != "Windows 10/11" || a.IP != "10.0.0.1" || !a.Muted || a.Metrics == nil || a.Metrics.BitrateKbps != 2800 ||
		a.Metrics.Layer != "h" || a.Metrics.LayerReason != "loss" {
		t.Fatalf("aluno = %+v", a)
	}
	if det.Participants[0].Metrics != nil {
		t.Fatal("professor sem PeerConnection de assinante não tem métricas")
	}
	if !det.Messages[1].Deleted {
		t.Fatal("mensagem apagada deveria vir marcada")
	}

	for _, target := range []string{"/api/rooms/fechada", "/api/rooms/nao-existe", "/api/rooms/fechada/audit"} {
		if rec := e.do("GET", target, nil); rec.Code != 404 {
			t.Fatalf("%s = %d, want 404", target, rec.Code)
		}
	}
}

func TestService_AcoesEAuditoria(t *testing.T) {
	e := newSvcEnv(t)
	e.mod.banned = []signaling.ParticipantSnapshot{{ParticipantID: "a7"}}
	steps := []struct {
		method, target string
		body           any
		code           int
		call           string
	}{
		{"POST", "/api/rooms/sala/participants/a1/kick", map[string]bool{"ban": false}, 204, "kick a1"},
		{"POST", "/api/rooms/sala/participants/a1/kick", map[string]bool{"ban": true}, 204, "ban 2025116TADS0001|"},
		{"POST", "/api/rooms/sala/bans", map[string]string{"ip": "10.0.0.9"}, 204, "ban |10.0.0.9"},
		{"POST", "/api/rooms/sala/bans", map[string]string{}, 400, "ban |"},
		{"DELETE", "/api/rooms/sala/bans", map[string]string{"student_id": "2025116tads0001"}, 204, "unban 2025116tads0001|"},
		{"POST", "/api/rooms/sala/participants/a1/mute", map[string]int{"minutes": 15}, 204, "mute a1 15m0s"},
		{"POST", "/api/rooms/sala/participants/a1/mute", map[string]int{"minutes": 0}, 204, "mute a1 0s"},
		{"POST", "/api/rooms/sala/participants/a1/mute", map[string]int{"minutes": 7}, 400, ""},
		{"POST", "/api/rooms/sala/participants/a1/mute", map[string]string{}, 400, ""},
		{"DELETE", "/api/rooms/sala/participants/a1/mute", nil, 204, "unmute a1"},
		{"DELETE", "/api/rooms/sala/messages/m1", nil, 204, "delete m1"},
		{"DELETE", "/api/rooms/sala/messages/nao-existe", nil, 404, "delete nao-existe"},
		{"POST", "/api/rooms/sala/lock", map[string]bool{"locked": true}, 204, "lock on"},
		{"POST", "/api/rooms/sala/lock", map[string]string{}, 400, ""},
		{"POST", "/api/rooms/sala/chat-pause", map[string]bool{"paused": false}, 204, "pause off"},
		{"POST", "/api/rooms/sala/notice", map[string]string{"text": "Prova amanhã"}, 204, "notice Prova amanhã"},
		{"POST", "/api/rooms/sala/notice", map[string]string{"text": strings.Repeat("a", 301)}, 400, ""},
		{"POST", "/api/rooms/fechada/lock", map[string]bool{"locked": true}, 404, ""},
	}
	for _, s := range steps {
		before := len(e.mod.calls)
		rec := e.do(s.method, s.target, s.body)
		if rec.Code != s.code {
			t.Fatalf("%s %s = %d %s, want %d", s.method, s.target, rec.Code, rec.Body.String(), s.code)
		}
		if s.call != "" && (len(e.mod.calls) == before || e.mod.calls[len(e.mod.calls)-1] != s.call) {
			t.Fatalf("%s %s: chamada %v, want %q", s.method, s.target, e.mod.calls[before:], s.call)
		}
		if s.call == "" && len(e.mod.calls) != before {
			t.Fatalf("%s %s não deveria chamar o hub", s.method, s.target)
		}
	}
	if strings.Join(e.metrics.closed, ",") != "a1,a1,a7,a7" {
		t.Fatalf("PeerConnections fechadas = %v", e.metrics.closed)
	}

	rec := e.do("GET", "/api/rooms/sala/audit", nil)
	var audit struct {
		Events []AuditEvent `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &audit)
	kinds := []string{}
	for _, ev := range audit.Events {
		if ev.Actor != "ops" {
			t.Fatalf("ação do painel com autor %q", ev.Actor)
		}
		kinds = append(kinds, ev.Kind)
	}
	want := "kick,kick,ban,ban,unban,mute,mute,unmute,delete,lock,resume,notice"
	if strings.Join(kinds, ",") != want {
		t.Fatalf("auditoria = %v, want %s", kinds, want)
	}
}

func TestService_ErrosDoHub(t *testing.T) {
	e := newSvcEnv(t)
	e.mod.err = signaling.ErrNotStudent
	if rec := e.do("POST", "/api/rooms/sala/participants/prof/kick", nil); rec.Code != 400 {
		t.Fatalf("kick do professor = %d", rec.Code)
	}
	e.mod.err = signaling.ErrParticipantNotFound
	if rec := e.do("POST", "/api/rooms/sala/participants/x/mute", map[string]int{"minutes": 5}); rec.Code != 404 {
		t.Fatalf("mute inexistente = %d", rec.Code)
	}
	e.mod.err = errors.New("qualquer")
	if rec := e.do("POST", "/api/rooms/sala/participants/x/kick", nil); rec.Code != 500 {
		t.Fatalf("erro genérico = %d", rec.Code)
	}
}

func TestService_Exportacao(t *testing.T) {
	e := newSvcEnv(t)
	e.svc.audit.Record("sala", AuditEvent{Kind: AuditJoin, Actor: "aluno", Name: "Ana", StudentID: "2025116TADS0001", IP: "10.0.0.1"})
	e.svc.audit.Record("sala", AuditEvent{Kind: AuditConnect, Actor: "aluno", Name: "Ana", StudentID: "2025116TADS0001", IP: "10.0.0.1"})
	e.svc.audit.Record("sala", AuditEvent{Kind: AuditJoin, Actor: "aluno", Name: "Bruno", StudentID: "2025116TADS0002", IP: "10.0.0.2"})
	e.svc.audit.Record("sala", AuditEvent{Kind: AuditDisconnect, Actor: "aluno", Name: "Bruno", StudentID: "2025116TADS0002"})

	rec := e.do("GET", "/api/rooms/sala/export?kind=chat&format=csv", nil)
	body := rec.Body.Bytes()
	if rec.Code != 200 || !bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}) ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), `attachment; filename="chat-sala-`) {
		t.Fatalf("CSV do chat = %d %v", rec.Code, rec.Header())
	}
	r := csv.NewReader(bytes.NewReader(body[3:]))
	r.Comma = ';'
	rows, err := r.ReadAll()
	if err != nil || len(rows) != 3 || rows[0][0] != "enviada_em" {
		t.Fatalf("CSV = %v, %v", rows, err)
	}
	if rows[1][4] != "'=SOMA(1;2) & oi" {
		t.Fatalf("célula com fórmula deveria ser neutralizada e o HTML desfeito: %q", rows[1][4])
	}
	if rows[2][4] != "Mensagem apagada pelo moderador da transmissão" || rows[2][6] != "sim" {
		t.Fatalf("mensagem apagada no CSV = %v", rows[2])
	}

	rec = e.do("GET", "/api/rooms/sala/export?kind=presence&format=json", nil)
	var pres []presenceRow
	if err := json.Unmarshal(rec.Body.Bytes(), &pres); err != nil || len(pres) != 2 {
		t.Fatalf("presença = %s", rec.Body.String())
	}
	if pres[0].Name != "Ana" || !pres[0].Connected || pres[0].Connections != 1 || pres[1].Connected || pres[1].LastSeen == "" {
		t.Fatalf("presença = %+v", pres)
	}

	if rec := e.do("GET", "/api/rooms/sala/export?kind=audit&format=csv", nil); rec.Code != 200 {
		t.Fatalf("auditoria CSV = %d", rec.Code)
	}
	for _, q := range []string{"kind=x&format=csv", "kind=chat&format=xml", ""} {
		if rec := e.do("GET", "/api/rooms/sala/export?"+q, nil); rec.Code != 400 {
			t.Fatalf("export %q = %d", q, rec.Code)
		}
	}
}

func TestService_Logs(t *testing.T) {
	e := newSvcEnv(t)
	e.svc.logs.Write([]byte("um\ndois\n"))
	rec := e.do("GET", "/api/logs?after=1", nil)
	var out struct {
		Lines []LogLine `json:"lines"`
		Last  uint64    `json:"last"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Lines) != 1 || out.Lines[0].Text != "dois" || out.Last != 2 {
		t.Fatalf("logs = %s", rec.Body.String())
	}
}

// 058/RF-5841: log dos alunos por aluno e hora, com o motivo, em CSV e JSON.
func TestService_LogDosAlunos(t *testing.T) {
	e := newSvcEnv(t)
	t0 := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	rec := func(min int, ev AuditEvent) {
		ev.At = t0.Add(time.Duration(min) * time.Minute)
		e.svc.audit.Record("sala", ev)
	}
	rec(0, AuditEvent{Kind: AuditJoin, Actor: "aluno", Name: "Bia", StudentID: "2025116TADS0002", IP: "10.0.0.2", Detail: "Chrome"})
	rec(1, AuditEvent{Kind: AuditJoin, Actor: "aluno", Name: "Ana", StudentID: "2025116TADS0001", IP: "10.0.0.1", Detail: "Firefox"})
	rec(2, AuditEvent{Kind: AuditConnect, Actor: "aluno", Name: "Ana", StudentID: "2025116TADS0001", IP: "10.0.0.1"})
	rec(3, AuditEvent{Kind: AuditDisconnect, Actor: "aluno", Name: "Ana", StudentID: "2025116TADS0001", Detail: "sem resposta do navegador (provável queda de rede)"})
	rec(4, AuditEvent{Kind: AuditRefused, Actor: "aluno", Name: "Bia", StudentID: "2025116TADS0002", Detail: "sala trancada"})
	rec(5, AuditEvent{Kind: AuditLock, Actor: "ops"})
	rec(6, AuditEvent{Kind: AuditKick, Actor: "ops", Name: "Ana", StudentID: "2025116tads0001"})
	rec(7, AuditEvent{Kind: AuditConnect, Actor: "professor", Name: "Prof"})

	r := e.do("GET", "/api/rooms/sala/export?kind=students&format=json", nil)
	var rows []studentLogRow
	if err := json.Unmarshal(r.Body.Bytes(), &rows); err != nil || r.Code != 200 {
		t.Fatalf("JSON = %d %s", r.Code, r.Body.String())
	}
	got := []string{}
	for _, x := range rows {
		got = append(got, x.StudentID[len(x.StudentID)-1:]+":"+x.Kind)
	}
	if strings.Join(got, ",") != "1:join,1:connect,1:disconnect,1:kick,2:join,2:refused" {
		t.Fatalf("ordem = %v", got)
	}
	if rows[2].Detail != "sem resposta do navegador (provável queda de rede)" || rows[2].Event != "saiu" {
		t.Fatalf("saída = %+v", rows[2])
	}

	r = e.do("GET", "/api/rooms/sala/export?kind=students&format=csv", nil)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "aluno;matricula;quando;evento;motivo;ip") ||
		!strings.Contains(r.Body.String(), "entrada recusada;sala trancada") ||
		!strings.Contains(r.Header().Get("Content-Disposition"), `filename="students-sala-`) {
		t.Fatalf("CSV = %d %s", r.Code, r.Body.String())
	}
}

// 062/RF-6209: "Remover e banir" de aluno sem matrícula bane o IP dele e audita o ban com detalhe "IP".
func TestService_KickBanSemMatriculaBaneIP(t *testing.T) {
	e := newSvcEnv(t)
	rec := e.do("POST", "/api/rooms/sala/participants/c1/kick", map[string]bool{"ban": true})
	if rec.Code != 204 {
		t.Fatalf("kick+ban sem matrícula = %d %s", rec.Code, rec.Body.String())
	}
	if got := strings.Join(e.mod.calls, ","); got != "kick c1,ban |10.0.0.7" {
		t.Fatalf("chamadas = %s", got)
	}
	var audit struct {
		Events []AuditEvent `json:"events"`
	}
	_ = json.Unmarshal(e.do("GET", "/api/rooms/sala/audit", nil).Body.Bytes(), &audit)
	if len(audit.Events) != 2 {
		t.Fatalf("auditoria = %+v", audit.Events)
	}
	var ban AuditEvent
	for _, ev := range audit.Events {
		if ev.Kind == AuditBan {
			ban = ev
		}
	}
	if ban.Kind != AuditBan || ban.Detail != "IP" || ban.IP != "10.0.0.7" || ban.Name != "Convidada" || ban.StudentID != "" {
		t.Fatalf("ban auditado = %+v", ban)
	}
}

// 062/RF-6210: presença e log dos alunos agrupam pela matrícula e, sem ela, pelo nome normalizado, com a coluna da
// matrícula vazia; alunos com e sem matrícula convivem.
func TestService_PresencaELogSemMatricula(t *testing.T) {
	e := newSvcEnv(t)
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	rec := func(min int, ev AuditEvent) {
		ev.At = t0.Add(time.Duration(min) * time.Minute)
		e.svc.audit.Record("sala", ev)
	}
	rec(0, AuditEvent{Kind: AuditJoin, Actor: "aluno", Name: "Ana", StudentID: "2025116TADS0001", IP: "10.0.0.1"})
	rec(1, AuditEvent{Kind: AuditJoin, Actor: "aluno", Name: "Carla Convidada", IP: "10.0.0.7"})
	rec(2, AuditEvent{Kind: AuditConnect, Actor: "aluno", Name: "Carla Convidada", IP: "10.0.0.7"})
	rec(3, AuditEvent{Kind: AuditDisconnect, Actor: "aluno", Name: "Carla Convidada"})
	rec(4, AuditEvent{Kind: AuditJoin, Actor: "aluno", Name: "carla convidada", IP: "10.0.0.8"}) // reentrada (outra caixa)
	rec(5, AuditEvent{Kind: AuditJoin, Actor: "aluno", Name: "Diego", IP: "10.0.0.9"})
	rec(6, AuditEvent{Kind: AuditKick, Actor: "ops", Name: "Diego", IP: "10.0.0.9"})
	rec(7, AuditEvent{Kind: AuditBan, Actor: "ops", IP: "10.0.0.5", Detail: "1 removido(s)"}) // ban direto por IP, sem aluno

	r := e.do("GET", "/api/rooms/sala/export?kind=presence&format=json", nil)
	var pres []presenceRow
	if err := json.Unmarshal(r.Body.Bytes(), &pres); err != nil {
		t.Fatalf("presença = %s", r.Body.String())
	}
	byName := map[string]presenceRow{}
	for _, p := range pres {
		byName[strings.ToLower(strings.TrimSpace(p.Name))] = p
	}
	if len(pres) != 3 {
		t.Fatalf("esperado 3 linhas (Ana, Carla, Diego), obtido %+v", pres)
	}
	ana, carla, diego := byName["ana"], byName["carla convidada"], byName["diego"]
	if ana.StudentID != "2025116TADS0001" || !ana.Connected {
		t.Fatalf("Ana = %+v", ana)
	}
	if carla.StudentID != "" || carla.Connections != 1 || carla.LastSeen == "" || carla.IP != "10.0.0.8" {
		t.Fatalf("Carla (reentrada pelo nome) = %+v", carla)
	}
	if diego.StudentID != "" || !diego.Removed {
		t.Fatalf("Diego (removido, sem matrícula) = %+v", diego)
	}

	r = e.do("GET", "/api/rooms/sala/export?kind=students&format=json", nil)
	var rows []studentLogRow
	if err := json.Unmarshal(r.Body.Bytes(), &rows); err != nil {
		t.Fatalf("log = %s", r.Body.String())
	}
	got := []string{}
	for _, x := range rows {
		got = append(got, x.Name+":"+x.Kind)
	}
	want := "Ana:join,Carla Convidada:join,Carla Convidada:connect,Carla Convidada:disconnect,carla convidada:join,Diego:join,Diego:kick"
	if strings.Join(got, ",") != want {
		t.Fatalf("log = %v, want %s", got, want)
	}
	for _, x := range rows[1:] {
		if x.StudentID != "" {
			t.Fatalf("convidado com matrícula no log: %+v", x)
		}
	}

	r = e.do("GET", "/api/rooms/sala/export?kind=presence&format=csv", nil)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "carla convidada;;10.0.0.8") {
		t.Fatalf("CSV de presença sem a convidada com a matrícula vazia: %s", r.Body.String())
	}
}
