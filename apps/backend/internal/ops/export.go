package ops

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/MateusARJ/MLAB/apps/backend/internal/signaling"
)

// presenceRow é uma linha da presença: um aluno por matrícula, a partir da auditoria e de quem está conectado.
type presenceRow struct {
	Name        string `json:"name"`
	StudentID   string `json:"student_id"`
	IP          string `json:"ip"`
	FirstSeen   string `json:"first_seen"`
	LastSeen    string `json:"last_seen"`
	Connected   bool   `json:"connected"`
	Connections int    `json:"connections"`
	Removed     bool   `json:"removed"`
}

type chatRow struct {
	SentAt    string `json:"sent_at"`
	Name      string `json:"name"`
	StudentID string `json:"student_id"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	Pinned    bool   `json:"pinned"`
	Deleted   bool   `json:"deleted"`
}

// export baixa presença, chat ou auditoria da sala em CSV ou JSON (RF-5818).
func (s *Service) export(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.activeRoom(w, r)
	if !ok {
		return
	}
	kind, format := r.URL.Query().Get("kind"), r.URL.Query().Get("format")
	if (kind != "presence" && kind != "chat" && kind != "audit" && kind != "students") || (format != "csv" && format != "json") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "use kind=presence|chat|audit|students e format=csv|json"})
		return
	}
	snap, ok := s.snapshot(w, rm.ID)
	if !ok {
		return
	}
	events := s.audit.Events(rm.ID)

	var (
		rows   any
		header []string
		lines  [][]string
	)
	switch kind {
	case "presence":
		p := buildPresence(events, snap)
		rows = p
		header = []string{"nome", "matricula", "ip", "primeira_entrada", "ultima_saida", "conectado_agora", "conexoes", "removido"}
		for _, x := range p {
			lines = append(lines, []string{x.Name, x.StudentID, x.IP, x.FirstSeen, x.LastSeen, yesNo(x.Connected),
				strconv.Itoa(x.Connections), yesNo(x.Removed)})
		}
	case "chat":
		c := buildChat(snap)
		rows = c
		header = []string{"enviada_em", "nome", "matricula", "papel", "mensagem", "fixada", "apagada"}
		for _, x := range c {
			lines = append(lines, []string{x.SentAt, x.Name, x.StudentID, x.Role, x.Content, yesNo(x.Pinned), yesNo(x.Deleted)})
		}
	case "students":
		st := buildStudentLog(events)
		rows = st
		header = []string{"aluno", "matricula", "quando", "evento", "motivo", "ip"}
		for _, x := range st {
			lines = append(lines, []string{x.Name, x.StudentID, x.At, x.Event, x.Detail, x.IP})
		}
	case "audit":
		rows = events
		header = []string{"quando", "tipo", "autor", "nome", "matricula", "ip", "detalhe"}
		for _, e := range events {
			lines = append(lines, []string{fmtTime(e.At), e.Kind, e.Actor, e.Name, e.StudentID, e.IP, e.Detail})
		}
	}

	filename := fmt.Sprintf("%s-%s-%s.%s", kind, rm.ID, s.now().Format("20060102-1504"), format)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rows)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	_, _ = w.Write(csvBytes(header, lines))
}

// csvBytes gera CSV em UTF-8 com BOM e separador ";" (abre direto no Excel em pt-BR). Células que começam com
// = + - @ ganham um apóstrofo, para o Excel não executar fórmulas vindas do chat.
func csvBytes(header []string, lines [][]string) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // BOM do UTF-8
	cw := csv.NewWriter(&buf)
	cw.Comma = ';'
	cw.UseCRLF = true
	_ = cw.Write(header)
	for _, l := range lines {
		safe := make([]string, len(l))
		for i, c := range l {
			safe[i] = csvSafe(c)
		}
		_ = cw.Write(safe)
	}
	cw.Flush()
	return buf.Bytes()
}

func csvSafe(c string) string {
	if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
		return "'" + c
	}
	return c
}

// studentLogRow é uma linha do log dos alunos (RF-5841).
type studentLogRow struct {
	Name      string `json:"name"`
	StudentID string `json:"student_id"`
	At        string `json:"at"`
	Kind      string `json:"kind"`
	Event     string `json:"event"`
	Detail    string `json:"detail"`
	IP        string `json:"ip"`
}

var studentEventLabels = map[string]string{
	AuditJoin:       "entrou pelo link",
	AuditConnect:    "conectou",
	AuditDisconnect: "saiu",
	AuditRefused:    "entrada recusada",
	AuditKick:       "removido pelo moderador",
	AuditBan:        "banido pelo moderador",
	AuditUnban:      "banimento desfeito",
	AuditMute:       "silenciado pelo moderador",
	AuditUnmute:     "silêncio desfeito",
	AuditDelete:     "mensagem apagada pelo moderador",
}

// alunoKey é a chave do aluno na presença e no log: a matrícula em maiúsculas ou, para quem entrou sem matrícula, o
// nome sem espaços nas pontas e em minúsculas (ADR 0016, 062/RF-6210). Vazia quando não há nenhum dos dois.
func alunoKey(studentID, name string) string {
	if k := strings.ToUpper(strings.TrimSpace(studentID)); k != "" {
		return k
	}
	if n := strings.ToLower(strings.TrimSpace(name)); n != "" {
		return "nome:" + n
	}
	return ""
}

// buildStudentLog filtra da auditoria os eventos de cada aluno e as ações do painel sobre ele, ordenados por aluno
// (matrícula ou, sem ela, nome) e hora (RF-5841, 062/RF-6210). O join leva o navegador no detalhe; os demais, o motivo.
func buildStudentLog(events []AuditEvent) []studentLogRow {
	type keyed struct {
		key string
		row studentLogRow
	}
	list := []keyed{}
	for _, e := range events {
		label, ok := studentEventLabels[e.Kind]
		key := alunoKey(e.StudentID, e.Name)
		if !ok || key == "" || (e.Actor != "aluno" && e.Actor != "ops") {
			continue
		}
		list = append(list, keyed{key: key, row: studentLogRow{
			Name: e.Name, StudentID: strings.ToUpper(strings.TrimSpace(e.StudentID)), At: fmtTime(e.At),
			Kind: e.Kind, Event: label, Detail: e.Detail, IP: e.IP,
		}})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].key != list[j].key {
			return list[i].key < list[j].key
		}
		return list[i].row.At < list[j].row.At
	})
	out := make([]studentLogRow, 0, len(list))
	for _, k := range list {
		out = append(out, k.row)
	}
	return out
}

func yesNo(b bool) string {
	if b {
		return "sim"
	}
	return "não"
}

func buildChat(snap signaling.HubSnapshot) []chatRow {
	out := make([]chatRow, 0, len(snap.Messages))
	for _, m := range snap.Messages {
		content := html.UnescapeString(m.Content)
		if m.Deleted {
			content = "Mensagem apagada pelo moderador da transmissão"
		}
		out = append(out, chatRow{
			SentAt: m.SentAt, Name: m.Name, StudentID: m.StudentID, Role: string(m.Role),
			Content: content, Pinned: m.Pinned, Deleted: m.Deleted,
		})
	}
	return out
}

// buildPresence junta, por matrícula (ou, sem ela, pelo nome — 062/RF-6210), as entradas e saídas da auditoria e quem
// está conectado agora.
func buildPresence(events []AuditEvent, snap signaling.HubSnapshot) []presenceRow {
	byID := map[string]*presenceRow{}
	order := []string{}
	get := func(sid, name string) *presenceRow {
		key := alunoKey(sid, name)
		row, ok := byID[key]
		if !ok {
			row = &presenceRow{StudentID: strings.ToUpper(strings.TrimSpace(sid))}
			byID[key] = row
			order = append(order, key)
		}
		if name != "" {
			row.Name = name
		}
		return row
	}
	for _, e := range events {
		if alunoKey(e.StudentID, e.Name) == "" || (e.Actor != "aluno" && e.Actor != "ops") {
			continue
		}
		switch e.Kind {
		case AuditJoin, AuditConnect:
			row := get(e.StudentID, e.Name)
			if row.FirstSeen == "" {
				row.FirstSeen = fmtTime(e.At)
			}
			if e.IP != "" {
				row.IP = e.IP
			}
			if e.Kind == AuditConnect {
				row.Connections++
			}
		case AuditDisconnect:
			get(e.StudentID, e.Name).LastSeen = fmtTime(e.At)
		case AuditKick, AuditBan:
			if e.Actor == "ops" {
				if row, ok := byID[alunoKey(e.StudentID, e.Name)]; ok {
					row.Removed = true
				}
			}
		}
	}
	for _, p := range snap.Participants {
		if p.Role != signaling.RoleAluno {
			continue
		}
		row := get(p.StudentID, p.Name)
		row.Connected = true
		if row.IP == "" {
			row.IP = p.IP
		}
		if row.FirstSeen == "" {
			row.FirstSeen = fmtTime(p.ConnectedAt)
		}
	}
	out := make([]presenceRow, 0, len(order))
	for _, k := range order {
		out = append(out, *byID[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
