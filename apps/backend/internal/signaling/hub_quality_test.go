package signaling

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// quality-report do aluno no hub (059/T5908, C-5910).

const validQualityReport = `{"fps":57,"frames_received":18234,"frames_decoded":18210,"frames_dropped":12,` +
	`"freeze_count":2,"packets_lost":31,"packets_received":120443,"width":1920,"height":1080}`

func TestParseQualityReport(t *testing.T) {
	if p, ok := parseQualityReport(json.RawMessage(validQualityReport)); !ok || p.FPS != 57 || p.FreezeCount != 2 || p.Width != 1920 {
		t.Fatalf("relatório válido recusado ou lido errado: %+v %v", p, ok)
	}

	invalid := map[string]string{
		"fps acima de 120":      strings.Replace(validQualityReport, `"fps":57`, `"fps":121`, 1),
		"fps fracionário":       strings.Replace(validQualityReport, `"fps":57`, `"fps":57.5`, 1),
		"contador negativo":     strings.Replace(validQualityReport, `"packets_lost":31`, `"packets_lost":-1`, 1),
		"contador acima de 2³¹": strings.Replace(validQualityReport, `"frames_dropped":12`, `"frames_dropped":2147483649`, 1),
		"largura acima de 7680": strings.Replace(validQualityReport, `"width":1920`, `"width":7681`, 1),
		"campo ausente":         strings.Replace(validQualityReport, `"height":1080`, `"outro":1`, 1),
		"texto no lugar":        strings.Replace(validQualityReport, `"fps":57`, `"fps":"57"`, 1),
		"não é objeto":          `[1,2,3]`,
	}
	for name, raw := range invalid {
		if _, ok := parseQualityReport(json.RawMessage(raw)); ok {
			t.Errorf("%s: deveria descartar o relatório inteiro", name)
		}
	}
}

func TestQualityReport_SoDoAlunoEUmPorSegundo(t *testing.T) {
	sfu := &mediaRecordingSFU{}
	hub := newHub("sala-quality-059", sfu)
	t.Cleanup(func() { hub.BroadcastRoomClosed() })

	prof := newSessionTestClient(hub, "prof-1", "", RoleProfessor)
	join(t, hub, prof)
	aluno := newSessionTestClient(hub, "aluno-1", "2026ABCD0001", RoleAluno)
	join(t, hub, aluno)
	drain(aluno)

	send := func(c *Client, raw string, at time.Time) {
		hub.exec(func() {
			hub.onQualityReport(c, WsMessage{Type: TypeQualityReport, Payload: json.RawMessage(raw)}, at)
		})
	}
	t0 := time.Now()
	send(prof, validQualityReport, t0)                                                                  // professor: ignorado
	send(aluno, validQualityReport, t0)                                                                 // aceito
	send(aluno, validQualityReport, t0.Add(500*time.Millisecond))                                       // antes de 1 s: ignorado
	send(aluno, strings.Replace(validQualityReport, `"fps":57`, `"fps":999`, 1), t0.Add(2*time.Second)) // inválido
	send(aluno, strings.Replace(validQualityReport, `"fps":57`, `"fps":30`, 1), t0.Add(2100*time.Millisecond))

	var quality []string
	for _, call := range sfu.recorded() {
		if strings.HasPrefix(call, "quality:") {
			quality = append(quality, call)
		}
	}
	want := []string{"quality:aluno-1:57:2", "quality:aluno-1:30:2"}
	if strings.Join(quality, ",") != strings.Join(want, ",") {
		t.Fatalf("relatórios repassados = %v, want %v", quality, want)
	}
	if msgs := mustDrain(aluno); len(msgs) != 0 {
		for _, m := range msgs {
			if m.Type == TypeError {
				t.Fatalf("relatório descartado não responde erro ao aluno: %+v", m)
			}
		}
	}

	// A mensagem pelo roteamento normal também chega ao handler, sem resposta de tipo desconhecido.
	outro := newSessionTestClient(hub, "aluno-2", "2026ABCD0002", RoleAluno)
	join(t, hub, outro)
	drain(outro)
	hub.exec(func() {
		hub.route(&envelope{client: outro, msg: WsMessage{Type: TypeQualityReport, Payload: json.RawMessage(validQualityReport)}})
	})
	found := false
	for _, call := range sfu.recorded() {
		found = found || call == "quality:aluno-2:57:2"
	}
	if !found {
		t.Fatal("o roteamento deveria levar o quality-report ao handler")
	}
	if _, gotErr := findMsg(mustDrain(outro), TypeError); gotErr {
		t.Fatal("quality-report não é tipo desconhecido")
	}
}
