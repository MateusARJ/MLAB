package ops

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadAppLog(t *testing.T) {
	if lines, last := ReadAppLog("", 0); len(lines) != 0 || last != 0 {
		t.Fatal("sem caminho devolve vazio")
	}
	if lines, _ := ReadAppLog(filepath.Join(t.TempDir(), "nao-existe.log"), 0); len(lines) != 0 {
		t.Fatal("sem arquivo devolve vazio")
	}

	path := filepath.Join(t.TempDir(), "mlab-main.log")
	if err := os.WriteFile(path, []byte("um\r\ndois\ntrês\nparcial"), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, last := ReadAppLog(path, 0)
	if len(lines) != 3 || lines[0].Text != "um" || lines[2].Text != "três" {
		t.Fatalf("linhas = %+v (a linha sem quebra ainda está sendo escrita)", lines)
	}
	if lines[0].Seq != 1 || lines[1].Seq != 5 || last != lines[2].Seq {
		t.Fatalf("seq = %d, %d, last %d", lines[0].Seq, lines[1].Seq, last)
	}
	after, _ := ReadAppLog(path, lines[1].Seq)
	if len(after) != 1 || after[0].Text != "três" {
		t.Fatalf("after = %+v", after)
	}
}

func TestReadAppLog_ArquivoGrande(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mlab-main.log")
	var b strings.Builder
	for i := 0; b.Len() < 3*appLogMaxBytes; i++ {
		fmt.Fprintf(&b, "linha %06d %s\n", i, strings.Repeat("x", 80))
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, last := ReadAppLog(path, 0)
	if len(lines) != logBufferSize {
		t.Fatalf("deveria devolver %d linhas, devolveu %d", logBufferSize, len(lines))
	}
	if !strings.HasPrefix(lines[0].Text, "linha ") || last != lines[len(lines)-1].Seq {
		t.Fatalf("primeira linha cortada ou last errado: %q", lines[0].Text)
	}
	content := b.String()
	for _, l := range lines[:3] {
		if !strings.HasPrefix(content[l.Seq-1:], l.Text) {
			t.Fatalf("seq %d não aponta para o início da linha %q", l.Seq, l.Text)
		}
	}
}

func TestService_LogDoAppEDownload(t *testing.T) {
	e := newSvcEnv(t)
	e.svc.logs.Write([]byte("backend 1\nbackend 2\n"))
	path := filepath.Join(t.TempDir(), "mlab-main.log")
	_ = os.WriteFile(path, []byte("[Janela] [WebRTC Publisher] conectado\n"), 0o600)
	e.svc.SetAppLogFile(path)

	rec := e.do("GET", "/api/logs?source=app", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "WebRTC Publisher") {
		t.Fatalf("log do app = %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("GET", "/api/logs?source=xyz", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("fonte inválida = %d", rec.Code)
	}

	rec = e.do("GET", "/api/logs/export?source=backend", nil)
	if rec.Code != 200 || rec.Body.String() != "backend 1\nbackend 2\n" ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), `attachment; filename="log-backend-`) ||
		!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("download do backend = %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
	rec = e.do("GET", "/api/logs/export?source=app", nil)
	if rec.Code != 200 || rec.Body.String() != "[Janela] [WebRTC Publisher] conectado\n" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), `filename="log-app-`) {
		t.Fatalf("download do app = %d %q", rec.Code, rec.Body.String())
	}
	if rec := e.do("GET", "/api/logs/export?source=xyz", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("download com fonte inválida = %d", rec.Code)
	}
}
