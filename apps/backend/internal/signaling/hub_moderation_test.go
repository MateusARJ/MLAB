package signaling

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MateusARJ/MLAB/apps/backend/internal/auth"
	"github.com/gorilla/websocket"
)

// Testes da moderação pelo painel de diagnóstico (058/T5805).

func modClient(hub *Hub, pid, studentID string, role Role, ip string) *Client {
	c := newSessionTestClient(hub, pid, studentID, role)
	c.ip = ip
	c.userAgent = "UA " + pid
	c.connectedAt = time.Now()
	return c
}

// join registra o cliente pela goroutine do hub.
func join(t *testing.T, hub *Hub, c *Client) {
	t.Helper()
	if !hub.enroll(c) {
		t.Fatal("hub encerrado")
	}
	// Uma ação vazia pela run() garante que o registro terminou.
	hub.exec(func() {})
}

// drain lê, sem bloquear, as mensagens pendentes do cliente. closed indica que o canal foi fechado.
func drain(c *Client) (msgs []WsMessage, closed bool) {
	for {
		select {
		case raw, ok := <-c.send:
			if !ok {
				return msgs, true
			}
			var m WsMessage
			_ = json.Unmarshal(raw, &m)
			msgs = append(msgs, m)
		default:
			return msgs, false
		}
	}
}

func findMsg(msgs []WsMessage, typ string) (WsMessage, bool) {
	for _, m := range msgs {
		if m.Type == typ {
			return m, true
		}
	}
	return WsMessage{}, false
}

func sendChat(hub *Hub, c *Client, content string) {
	hub.exec(func() {
		hub.route(&envelope{client: c, msg: WsMessage{Type: TypeChatMessage, Payload: mustMarshal(ChatSendPayload{Content: content})}})
	})
}

func errorCode(msgs []WsMessage) string {
	if m, ok := findMsg(msgs, TypeError); ok {
		var p ErrorPayload
		_ = json.Unmarshal(m.Payload, &p)
		return p.Code
	}
	return ""
}

func TestModeracao_KickFecha4003EAvisaSaidaComum(t *testing.T) {
	hub := newHub("sala-kick", nil)
	prof := modClient(hub, "prof", "", RoleProfessor, "127.0.0.1")
	aluno := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "192.168.0.10")
	join(t, hub, prof)
	join(t, hub, aluno)
	drain(prof)

	p, err := hub.Kick("a1")
	if err != nil || p.StudentID != "2025116TADS0001" || p.IP != "192.168.0.10" {
		t.Fatalf("Kick = %+v, %v", p, err)
	}
	if _, closed := drain(aluno); !closed || aluno.closeCode != CloseRemovedByModerator || aluno.closeReason != "Removed By Moderator" {
		t.Fatalf("aluno deveria ser fechado com 4003, veio %d %q", aluno.closeCode, aluno.closeReason)
	}
	msgs, _ := drain(prof)
	if _, ok := findMsg(msgs, TypeParticipantLeft); !ok {
		t.Fatal("o professor deveria ver o aluno sair da lista")
	}
	for _, m := range msgs {
		if m.Type != TypeParticipantLeft && m.Type != TypeParticipantsUpdate {
			t.Fatalf("o professor não deveria receber %q (RN-5804)", m.Type)
		}
	}
	hub.exec(func() {
		if _, ok := hub.clients["a1"]; ok {
			t.Error("aluno removido continua na sala")
		}
	})

	if _, err := hub.Kick("prof"); !errors.Is(err, ErrNotStudent) {
		t.Fatalf("Kick do professor = %v, want ErrNotStudent", err)
	}
	if _, err := hub.Kick("ninguem"); !errors.Is(err, ErrParticipantNotFound) {
		t.Fatalf("Kick inexistente = %v", err)
	}
}

func TestModeracao_BanPorMatriculaRecusaReconexao(t *testing.T) {
	hub := newHub("sala-ban", nil)
	aluno := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "10.0.0.1")
	outro := modClient(hub, "a2", "2025116TADS0002", RoleAluno, "10.0.0.2")
	join(t, hub, aluno)
	join(t, hub, outro)

	removed, err := hub.Ban("2025116tads0001", "")
	if err != nil || len(removed) != 1 || removed[0].ParticipantID != "a1" {
		t.Fatalf("Ban = %+v, %v", removed, err)
	}
	if _, closed := drain(aluno); !closed || aluno.closeCode != CloseRemovedByModerator {
		t.Fatal("aluno banido deveria ser removido com 4003")
	}
	if _, closed := drain(outro); closed {
		t.Fatal("outro aluno não deveria ser afetado")
	}
	if banned, _ := hub.JoinModeration(" 2025116TADS0001 ", "9.9.9.9"); !banned {
		t.Fatal("join da matrícula banida deveria ser recusado")
	}

	// Reconexão com o token antigo (mesmo participante) é recusada com 4003 e não entra na sala.
	volta := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "10.0.0.1")
	join(t, hub, volta)
	if _, closed := drain(volta); !closed || volta.closeCode != CloseRemovedByModerator {
		t.Fatal("reconexão do banido deveria ser recusada com 4003")
	}
	hub.exec(func() {
		if _, ok := hub.clients["a1"]; ok {
			t.Error("banido não pode entrar na sala")
		}
	})

	if err := hub.Unban("2025116TADS0001", ""); err != nil {
		t.Fatal(err)
	}
	if banned, _ := hub.JoinModeration("2025116TADS0001", ""); banned {
		t.Fatal("Unban deveria liberar a matrícula")
	}
	if _, err := hub.Ban("", " "); !errors.Is(err, ErrEmptyBan) {
		t.Fatalf("ban vazio = %v", err)
	}
}

func TestModeracao_BanPorIP(t *testing.T) {
	hub := newHub("sala-ban-ip", nil)
	a := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "10.0.0.5")
	b := modClient(hub, "a2", "2025116TADS0002", RoleAluno, "10.0.0.5")
	c := modClient(hub, "a3", "2025116TADS0003", RoleAluno, "10.0.0.6")
	prof := modClient(hub, "prof", "", RoleProfessor, "10.0.0.5")
	for _, x := range []*Client{a, b, c, prof} {
		join(t, hub, x)
	}
	removed, err := hub.Ban("", "10.0.0.5")
	if err != nil || len(removed) != 2 {
		t.Fatalf("Ban por IP removeu %d, err %v", len(removed), err)
	}
	if _, closed := drain(c); closed {
		t.Fatal("aluno de outro IP não deveria sair")
	}
	if _, closed := drain(prof); closed {
		t.Fatal("o professor nunca é removido pelo ban")
	}
	if banned, _ := hub.JoinModeration("2025116TADS0009", "10.0.0.5"); !banned {
		t.Fatal("IP banido deveria recusar o join")
	}
}

func TestModeracao_SilencioPorMatricula(t *testing.T) {
	hub := newHub("sala-mute", nil)
	aluno := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "10.0.0.1")
	join(t, hub, aluno)
	drain(aluno)

	p, err := hub.Mute("a1", 0)
	if err != nil || !p.Muted || !p.MutedUntil.IsZero() {
		t.Fatalf("Mute = %+v, %v", p, err)
	}
	msgs, _ := drain(aluno)
	m, ok := findMsg(msgs, TypeChatMuted)
	var mp ChatMutedPayload
	_ = json.Unmarshal(m.Payload, &mp)
	if !ok || !mp.Muted || mp.Until != "" {
		t.Fatalf("chat-muted = %+v", mp)
	}

	sendChat(hub, aluno, "oi")
	msgs, _ = drain(aluno)
	if errorCode(msgs) != errCodeChatMuted {
		t.Fatal("aluno silenciado deveria receber CHAT_MUTED")
	}
	hub.exec(func() {
		if len(hub.chatHistory) != 0 {
			t.Error("mensagem do silenciado não pode entrar no histórico")
		}
	})

	// Reconexão: o silêncio segue a matrícula.
	hub.exec(func() { hub.onUnregister(aluno) })
	volta := modClient(hub, "a1b", "2025116TADS0001", RoleAluno, "10.0.0.1")
	join(t, hub, volta)
	msgs, _ = drain(volta)
	if _, ok := findMsg(msgs, TypeChatMuted); !ok {
		t.Fatal("ao reconectar, o aluno silenciado deveria receber chat-muted")
	}

	if _, err := hub.Unmute("a1b"); err != nil {
		t.Fatal(err)
	}
	drain(volta)
	sendChat(hub, volta, "voltei")
	msgs, _ = drain(volta)
	if errorCode(msgs) != "" {
		t.Fatal("depois do Unmute a mensagem deveria passar")
	}
}

func TestModeracao_SilencioComPrazoVence(t *testing.T) {
	hub := newHub("sala-mute-prazo", nil)
	aluno := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "")
	join(t, hub, aluno)
	p, err := hub.Mute("a1", 20*time.Millisecond)
	if err != nil || p.MutedUntil.IsZero() {
		t.Fatalf("Mute com prazo = %+v, %v", p, err)
	}
	time.Sleep(40 * time.Millisecond)
	drain(aluno)
	sendChat(hub, aluno, "liberado")
	msgs, _ := drain(aluno)
	if errorCode(msgs) != "" {
		t.Fatal("silêncio vencido não deveria bloquear")
	}
	if _, err := hub.Mute("ninguem", 0); !errors.Is(err, ErrParticipantNotFound) {
		t.Fatal("Mute de inexistente deveria falhar")
	}
}

func TestModeracao_ApagarMensagem(t *testing.T) {
	hub := newHub("sala-delete", nil)
	prof := modClient(hub, "prof", "", RoleProfessor, "")
	aluno := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "")
	join(t, hub, prof)
	join(t, hub, aluno)
	sendChat(hub, aluno, "mensagem ruim")
	var id string
	hub.exec(func() {
		id = hub.chatHistory[0].MessageID
		hub.chatHistory[0].Pinned = true
		hub.pinnedPublic[id] = true
	})
	drain(prof)
	drain(aluno)

	orig, err := hub.DeleteMessage(id)
	if err != nil || orig.Content != "mensagem ruim" {
		t.Fatalf("DeleteMessage = %+v, %v", orig, err)
	}
	for _, c := range []*Client{prof, aluno} {
		msgs, _ := drain(c)
		m, ok := findMsg(msgs, TypeChatMessageDeleted)
		var p ChatMessageDeletedPayload
		_ = json.Unmarshal(m.Payload, &p)
		if !ok || p.MessageID != id {
			t.Fatalf("%s não recebeu chat-message-deleted", c.participantID)
		}
	}
	hub.exec(func() {
		m := hub.chatHistory[0]
		if !m.Deleted || m.Content != "" || m.Pinned || hub.pinnedPublic[id] {
			t.Errorf("histórico após apagar = %+v", m)
		}
	})
	if _, err := hub.DeleteMessage(id); !errors.Is(err, ErrMessageNotFound) {
		t.Fatal("apagar de novo deveria dar ErrMessageNotFound")
	}

	novo := modClient(hub, "a2", "2025116TADS0002", RoleAluno, "")
	join(t, hub, novo)
	msgs, _ := drain(novo)
	h, ok := findMsg(msgs, TypeChatHistory)
	var hp ChatHistoryPayload
	_ = json.Unmarshal(h.Payload, &hp)
	if !ok || len(hp.Messages) != 1 || !hp.Messages[0].Deleted || hp.Messages[0].Content != "" {
		t.Fatalf("quem entra depois deveria ver a mensagem apagada: %+v", hp)
	}
}

func TestModeracao_PausaAvisoETranca(t *testing.T) {
	hub := newHub("sala-controle", nil)
	prof := modClient(hub, "prof", "", RoleProfessor, "")
	aluno := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "")
	join(t, hub, prof)
	join(t, hub, aluno)

	if err := hub.SetChatPaused(true); err != nil {
		t.Fatal(err)
	}
	drain(prof)
	drain(aluno)
	sendChat(hub, aluno, "posso?")
	if code := errorCode(func() []WsMessage { m, _ := drain(aluno); return m }()); code != errCodeChatPaused {
		t.Fatalf("aluno com chat pausado recebeu %q", code)
	}
	sendChat(hub, prof, "o professor fala")
	if msgs, _ := drain(prof); errorCode(msgs) != "" {
		t.Fatal("o professor segue enviando com o chat pausado")
	}

	texto, err := hub.SetNotice("  <b>Prova</b> amanhã  ")
	if err != nil || texto != "&lt;b&gt;Prova&lt;/b&gt; amanhã" {
		t.Fatalf("SetNotice = %q, %v", texto, err)
	}
	if err := hub.SetLocked(true); err != nil {
		t.Fatal(err)
	}
	if _, locked := hub.JoinModeration("2025116TADS0009", ""); !locked {
		t.Fatal("sala deveria estar trancada")
	}

	novo := modClient(hub, "a2", "2025116TADS0002", RoleAluno, "")
	join(t, hub, novo)
	msgs, _ := drain(novo)
	if _, ok := findMsg(msgs, TypeChatPaused); !ok {
		t.Fatal("novo participante deveria receber chat-paused")
	}
	n, ok := findMsg(msgs, TypeModeratorNotice)
	var np ModeratorNoticePayload
	_ = json.Unmarshal(n.Payload, &np)
	if !ok || np.Text != texto {
		t.Fatal("novo participante deveria receber o aviso")
	}

	snap, err := hub.Snapshot()
	if err != nil || !snap.Locked || !snap.ChatPaused || snap.Notice != texto || len(snap.Participants) != 3 {
		t.Fatalf("Snapshot = %+v, %v", snap, err)
	}
	if _, err := hub.SetNotice(""); err != nil {
		t.Fatal(err)
	}
	if snap, _ := hub.Snapshot(); snap.Notice != "" {
		t.Fatal("aviso vazio deveria remover")
	}
}

func TestModeracao_SnapshotEAuditoria(t *testing.T) {
	var mu sync.Mutex
	var events []AuditEntry
	hub := newHubWithCallbacks("sala-snap", nil, hubCallbacks{onAudit: func(_ string, e AuditEntry) {
		mu.Lock()
		events = append(events, e)
		mu.Unlock()
	}})
	aluno := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "192.168.0.7")
	join(t, hub, aluno)
	if _, err := hub.Mute("a1", time.Minute); err != nil {
		t.Fatal(err)
	}
	snap, _ := hub.Snapshot()
	p := snap.Participants[0]
	if p.IP != "192.168.0.7" || p.UserAgent != "UA a1" || !p.Muted || p.MutedUntil.IsZero() {
		t.Fatalf("participante = %+v", p)
	}
	if _, err := hub.Ban("2025116TADS0001", ""); err != nil {
		t.Fatal(err)
	}
	volta := modClient(hub, "a9", "2025116TADS0001", RoleAluno, "192.168.0.7")
	join(t, hub, volta)

	mu.Lock()
	defer mu.Unlock()
	kinds := []string{}
	for _, e := range events {
		kinds = append(kinds, e.Kind)
	}
	want := []string{"connect", "disconnect", "refused"}
	if len(kinds) != len(want) {
		t.Fatalf("eventos = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("eventos = %v, want %v", kinds, want)
		}
	}
	if events[0].IP != "192.168.0.7" || events[0].Actor != "aluno" {
		t.Fatalf("evento = %+v", events[0])
	}
}

func TestModeracao_SalaEncerradaLimpaEstado(t *testing.T) {
	hub := newHub("sala-fim", nil)
	if _, err := hub.Ban("2025116TADS0001", "1.2.3.4"); err != nil {
		t.Fatal(err)
	}
	if err := hub.SetLocked(true); err != nil {
		t.Fatal(err)
	}
	hub.BroadcastRoomClosed()
	<-hub.done
	if banned, locked := hub.JoinModeration("2025116TADS0001", "1.2.3.4"); banned || locked {
		t.Fatal("o estado da moderação deveria sumir com a sala (RN-5803)")
	}
	if _, err := hub.Snapshot(); !errors.Is(err, ErrRoomUnavailable) {
		t.Fatalf("Snapshot com o hub encerrado = %v", err)
	}
	if err := hub.SetChatPaused(true); !errors.Is(err, ErrRoomUnavailable) {
		t.Fatal("ação com o hub encerrado deveria falhar")
	}
}

// 058/RF-5833: o JWT do painel não entra na sinalização.
func TestServeWS_RecusaPapelAdmin(t *testing.T) {
	t.Setenv("JWT_SECRET", "segredo-de-teste-123456789")
	tok, err := auth.SignToken(auth.AdminMapClaims(1))
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(nil, nil)
	req := httptest.NewRequest("GET", "/ws/rooms/sala/signal?token="+tok, nil)
	req.SetPathValue("roomId", "sala")
	rec := httptest.NewRecorder()
	h.serveWS(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestHandler_ModeracaoSemSala(t *testing.T) {
	h := NewHandler(newStoreComSala(t, "sala-existe"), nil)
	if banned, locked := h.JoinModeration("sala-existe", "x", "y"); banned || locked {
		t.Fatal("sala sem hub não tem moderação")
	}
	if snap, err := h.RoomSnapshot("sala-existe"); err != nil || len(snap.Participants) != 0 {
		t.Fatalf("snapshot sem hub = %+v, %v", snap, err)
	}
	if err := h.SetLocked("sala-existe", true); err != nil {
		t.Fatalf("trancar sala ativa sem conexões = %v", err)
	}
	if _, locked := h.JoinModeration("sala-existe", "x", ""); !locked {
		t.Fatal("a tranca deveria valer mesmo sem conexões")
	}
	if err := h.SetLocked("nao-existe", true); !errors.Is(err, ErrRoomUnavailable) {
		t.Fatalf("sala inexistente = %v", err)
	}
}

// 058/RF-5839: motivo da saída a partir do fim da leitura do WebSocket.
func TestClassifyReadError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&websocket.CloseError{Code: websocket.CloseGoingAway}, "saiu da transmissão (código 1001)"},
		{&websocket.CloseError{Code: websocket.CloseNormalClosure}, "saiu da transmissão (código 1000)"},
		{&websocket.CloseError{Code: websocket.CloseAbnormalClosure}, "conexão interrompida (código 1006)"},
		{&websocket.CloseError{Code: 4100}, "conexão encerrada pelo navegador (código 4100)"},
		{timeoutErr{}, "sem resposta do navegador (provável queda de rede)"},
		{errors.New("connection reset"), "conexão interrompida"},
	}
	for _, c := range cases {
		if got := classifyReadError(c.err); got != c.want {
			t.Errorf("classifyReadError(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

// 058/RF-5839: a auditoria leva o motivo de cada saída.
func TestModeracao_MotivoDasSaidas(t *testing.T) {
	var mu sync.Mutex
	details := map[string]string{}
	hub := newHubWithCallbacks("sala-motivos", nil, hubCallbacks{onAudit: func(_ string, e AuditEntry) {
		if e.Kind == "disconnect" {
			mu.Lock()
			details[e.Name] = e.Detail
			mu.Unlock()
		}
	}})
	saiu := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "")
	caiu := modClient(hub, "a2", "2025116TADS0002", RoleAluno, "")
	removido := modClient(hub, "a3", "2025116TADS0003", RoleAluno, "")
	substituido := modClient(hub, "a4", "2025116TADS0004", RoleAluno, "")
	ficou := modClient(hub, "a5", "2025116TADS0005", RoleAluno, "")
	for _, c := range []*Client{saiu, caiu, removido, substituido, ficou} {
		join(t, hub, c)
	}

	saiu.leaveReason = classifyReadError(&websocket.CloseError{Code: websocket.CloseGoingAway})
	caiu.leaveReason = classifyReadError(timeoutErr{})
	hub.exec(func() {
		hub.onUnregister(saiu)
		hub.onUnregister(caiu)
	})
	if _, err := hub.Kick("a3"); err != nil {
		t.Fatal(err)
	}
	join(t, hub, modClient(hub, "a4", "2025116TADS0004", RoleAluno, ""))
	hub.BroadcastRoomClosed()
	<-hub.done

	mu.Lock()
	defer mu.Unlock()
	want := map[string]string{
		"Aluno a1": "saiu da transmissão (código 1001)",
		"Aluno a2": "sem resposta do navegador (provável queda de rede)",
		"Aluno a3": "removido pelo moderador (código 4003)",
		"Aluno a5": "sala encerrada",
	}
	for name, w := range want {
		if details[name] != w {
			t.Errorf("%s: motivo %q, want %q", name, details[name], w)
		}
	}
	if details["Aluno a4"] != "sala encerrada" && !strings.Contains(details["Aluno a4"], "sessão substituída") {
		t.Errorf("a4: motivo %q", details["Aluno a4"])
	}
}

// 062/RF-6212 (ADR 0016): sem matrícula, o silêncio vale só para o participante silenciado. Outro convidado, o aluno
// com matrícula e o professor não são afetados nem recebem chat-muted; o painel mostra o convidado silenciado; o F5
// (mesmo participante) mantém o silêncio.
func TestModeracao_SilencioDeConvidadoSoParaEle(t *testing.T) {
	hub := newHub("sala-mute-062", nil)
	prof := modClient(hub, "prof", "", RoleProfessor, "127.0.0.1")
	conv1 := modClient(hub, "c1", "", RoleAluno, "10.0.0.7")
	conv2 := modClient(hub, "c2", "", RoleAluno, "10.0.0.8")
	aluno := modClient(hub, "a1", "2025116TADS0001", RoleAluno, "10.0.0.1")
	for _, c := range []*Client{prof, conv1, conv2, aluno} {
		join(t, hub, c)
	}
	for _, c := range []*Client{prof, conv1, conv2, aluno} {
		drain(c)
	}

	p, err := hub.Mute("c1", 0)
	if err != nil || !p.Muted {
		t.Fatalf("Mute do convidado = %+v, %v", p, err)
	}
	if msgs, _ := drain(conv1); !hasMsg(msgs, TypeChatMuted) {
		t.Fatal("o convidado silenciado deveria receber chat-muted")
	}
	for _, c := range []*Client{prof, conv2, aluno} {
		if msgs, _ := drain(c); hasMsg(msgs, TypeChatMuted) {
			t.Fatalf("%s não deveria receber chat-muted do silêncio de outro convidado", c.participantID)
		}
	}

	sendChat(hub, conv1, "oi")
	if msgs, _ := drain(conv1); errorCode(msgs) != errCodeChatMuted {
		t.Fatal("o convidado silenciado deveria receber CHAT_MUTED")
	}
	sendChat(hub, conv2, "posso falar")
	if msgs, _ := drain(conv2); errorCode(msgs) != "" {
		t.Fatal("outro convidado não pode ficar silenciado")
	}

	snap, err := hub.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range snap.Participants {
		if sp.Muted != (sp.ParticipantID == "c1") {
			t.Fatalf("snapshot: %s muted=%v", sp.ParticipantID, sp.Muted)
		}
	}

	// F5: o mesmo participante (mesmo token) volta silenciado.
	hub.exec(func() { hub.onUnregister(conv1) })
	volta := modClient(hub, "c1", "", RoleAluno, "10.0.0.7")
	join(t, hub, volta)
	if msgs, _ := drain(volta); !hasMsg(msgs, TypeChatMuted) {
		t.Fatal("ao reconectar com o mesmo token, o convidado deveria continuar silenciado")
	}

	// Desfazer o silêncio de um convidado não mexe em outro silenciado.
	if _, err := hub.Mute("c2", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.Unmute("c1"); err != nil {
		t.Fatal(err)
	}
	drain(volta)
	drain(conv2)
	sendChat(hub, volta, "voltei")
	if msgs, _ := drain(volta); errorCode(msgs) != "" {
		t.Fatal("depois do Unmute a mensagem do convidado deveria passar")
	}
	sendChat(hub, conv2, "ainda calado")
	if msgs, _ := drain(conv2); errorCode(msgs) != errCodeChatMuted {
		t.Fatal("o Unmute de um convidado não pode liberar outro")
	}
}

func hasMsg(msgs []WsMessage, typ string) bool {
	_, ok := findMsg(msgs, typ)
	return ok
}
