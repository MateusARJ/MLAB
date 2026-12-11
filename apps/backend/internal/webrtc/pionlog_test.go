package webrtc

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func newTestPionFactory() (*pionLoggerFactory, *[]string, *time.Time) {
	lines := []string{}
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	f := newPionLoggerFactory()
	f.now = func() time.Time { return now }
	f.printf = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	return f, &lines, &now
}

func TestPionLog_AvisosSoDosEscoposEscolhidos(t *testing.T) {
	f, lines, _ := newTestPionFactory()

	f.NewLogger("pc").Warnf("Could not determine PayloadType for SSRC %d", 123)
	f.NewLogger("ice").Warn("candidato descartado")
	f.NewLogger("interceptor").Warn("aviso de outro escopo")
	f.NewLogger("pc").Info("informação")
	f.NewLogger("pc").Debugf("depuração %d", 1)
	f.NewLogger("interceptor").Error("erro de outro escopo")

	want := []string{
		"[Pion] pc aviso: Could not determine PayloadType for SSRC 123",
		"[Pion] ice aviso: candidato descartado",
		"[Pion] interceptor erro: erro de outro escopo",
	}
	if strings.Join(*lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("linhas = %q, want %q", *lines, want)
	}
}

func TestPionLog_DeduplicaPorDezSegundos(t *testing.T) {
	f, lines, now := newTestPionFactory()
	l := f.NewLogger("srtp")

	l.Warn("pacote descartado")
	*now = now.Add(2 * time.Second)
	l.Warn("pacote descartado")
	l.Warn("pacote descartado")
	l.Warn("outra mensagem")
	*now = now.Add(9 * time.Second)
	l.Warn("pacote descartado")

	want := []string{
		"[Pion] srtp aviso: pacote descartado",
		"[Pion] srtp aviso: outra mensagem",
		"[Pion] srtp aviso: pacote descartado (repetida 2 vezes nos últimos 10s)",
	}
	if strings.Join(*lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("linhas = %q, want %q", *lines, want)
	}
}

func TestPionLog_MensagemNumaLinhaECurta(t *testing.T) {
	f, lines, _ := newTestPionFactory()
	sdp := "v=0\r\no=- 1 2 IN IP4 127.0.0.1\r\n" + strings.Repeat("a=candidate:1 1 udp 1 10.0.0.1 5000 typ host\r\n", 20)

	f.NewLogger("pc").Errorf("falha: %s", sdp)

	if len(*lines) != 1 {
		t.Fatalf("esperava 1 linha, veio %d", len(*lines))
	}
	line := (*lines)[0]
	if strings.ContainsAny(line, "\r\n") {
		t.Fatalf("linha com quebra: %q", line)
	}
	if len(line) > len("[Pion] pc erro: ")+pionLogMaxChars+len("…") {
		t.Fatalf("linha longa demais (%d)", len(line))
	}
}
