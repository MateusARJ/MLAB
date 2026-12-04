package ops

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// clock é um relógio manual para os testes de prazo.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)} }

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func TestSetupTokens(t *testing.T) {
	c := newClock()
	s := NewSetupTokens(c.now)
	if s.Valid("") || s.Valid("qualquer") {
		t.Fatal("sem emissão nenhum token vale")
	}
	t1, exp, err := s.Issue()
	if err != nil || len(t1) != 43 {
		t.Fatalf("Issue = %q, %v", t1, err)
	}
	if !exp.Equal(c.now().Add(5 * time.Minute)) {
		t.Fatalf("expira em %v", exp)
	}
	if !s.Valid(t1) {
		t.Fatal("token recém-emitido deveria valer")
	}

	t2, _, _ := s.Issue()
	if s.Valid(t1) || !s.Valid(t2) {
		t.Fatal("token novo deveria invalidar o anterior")
	}
	if !s.Consume(t2) || s.Valid(t2) || s.Consume(t2) {
		t.Fatal("token deveria valer uma única vez")
	}

	t3, _, _ := s.Issue()
	c.add(5*time.Minute - time.Second)
	if !s.Valid(t3) {
		t.Fatal("token deveria valer até 5 min")
	}
	c.add(time.Second)
	if s.Valid(t3) || s.Consume(t3) {
		t.Fatal("token vencido não deveria valer")
	}
}

func TestIPLimiter(t *testing.T) {
	c := newClock()
	l := NewIPLimiter(c.now)
	for i := 0; i < 4; i++ {
		if l.Fail("10.0.0.1") {
			t.Fatalf("falha %d não deveria bloquear", i+1)
		}
	}
	if l.Blocked("10.0.0.1") {
		t.Fatal("4 falhas não bloqueiam")
	}
	if !l.Fail("10.0.0.1") || !l.Blocked("10.0.0.1") {
		t.Fatal("5ª falha deveria bloquear")
	}
	if l.Blocked("10.0.0.2") {
		t.Fatal("o bloqueio é por IP")
	}
	c.add(15*time.Minute - time.Second)
	if !l.Blocked("10.0.0.1") {
		t.Fatal("bloqueio deveria durar 15 min")
	}
	c.add(time.Second)
	if l.Blocked("10.0.0.1") {
		t.Fatal("bloqueio deveria acabar em 15 min")
	}
}

func TestIPLimiter_JanelaDeFalhas(t *testing.T) {
	c := newClock()
	l := NewIPLimiter(c.now)
	for i := 0; i < 4; i++ {
		l.Fail("ip")
	}
	c.add(15*time.Minute + time.Second)
	if l.Fail("ip") || l.Blocked("ip") {
		t.Fatal("falhas fora da janela de 15 min não contam")
	}
}

func TestPreTokens(t *testing.T) {
	c := newClock()
	p := NewPreTokens(c.now)
	tok, err := p.Issue()
	if err != nil || !p.Valid(tok) {
		t.Fatal("pré-PIN recém-emitido deveria valer")
	}
	for i := range 2 {
		if p.FailPIN(tok) {
			t.Fatalf("PIN errado nº %d não deveria invalidar", i+1)
		}
	}
	if !p.FailPIN(tok) || p.Valid(tok) {
		t.Fatal("3º PIN errado deveria invalidar")
	}

	tok2, _ := p.Issue()
	if !p.Consume(tok2) || p.Consume(tok2) {
		t.Fatal("pré-PIN vale uma vez")
	}

	tok3, _ := p.Issue()
	c.add(2 * time.Minute)
	if p.Valid(tok3) || p.Consume(tok3) {
		t.Fatal("pré-PIN vence em 2 min")
	}

	tok4, _ := p.Issue()
	p.Reset()
	if p.Valid(tok4) {
		t.Fatal("Reset deveria descartar os tokens")
	}
	if !p.FailPIN("inexistente") {
		t.Fatal("FailPIN de token inexistente conta como invalidado")
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.168.0.23:51234"
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 200.10.20.30")
	if got := ClientIP(r, false); got != "192.168.0.23" {
		t.Fatalf("sem confiança = %q", got)
	}
	if got := ClientIP(r, true); got != "200.10.20.30" {
		t.Fatalf("com confiança deveria usar a última entrada, veio %q", got)
	}
	r.Header.Set("X-Forwarded-For", "lixo")
	if got := ClientIP(r, true); got != "192.168.0.23" {
		t.Fatalf("XFF inválido deveria cair no RemoteAddr, veio %q", got)
	}
	r6 := httptest.NewRequest("GET", "/", nil)
	r6.RemoteAddr = "[::1]:8080"
	if got := ClientIP(r6, false); got != "::1" {
		t.Fatalf("IPv6 = %q", got)
	}
}

func TestIsLoopback(t *testing.T) {
	cases := []struct {
		remote string
		header string
		want   bool
	}{
		{"127.0.0.1:5000", "", true},
		{"[::1]:5000", "", true},
		{"192.168.0.10:5000", "", false},
		{"127.0.0.1:5000", "X-Forwarded-For", false},
		{"127.0.0.1:5000", "Forwarded", false},
		{"127.0.0.1:5000", "X-Real-Ip", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.header != "" {
			r.Header.Set(c.header, "1.2.3.4")
		}
		if got := IsLoopback(r); got != c.want {
			t.Errorf("IsLoopback(%s, %s) = %v, want %v", c.remote, c.header, got, c.want)
		}
	}
}

func TestTrustForwardedFromEnv(t *testing.T) {
	t.Setenv("NGROK_URL", "")
	t.Setenv("PUBLIC_URL", "")
	if TrustForwardedFromEnv() {
		t.Fatal("sem proxy configurado não confia")
	}
	t.Setenv("NGROK_URL", "https://x.ngrok.app")
	if !TrustForwardedFromEnv() {
		t.Fatal("com NGROK_URL confia")
	}
}

func TestParseUserAgent(t *testing.T) {
	cases := []struct{ ua, browser, os string }{
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Chrome 131", "Windows 10/11"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.2903.86", "Edge 131", "Windows 10/11"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0", "Firefox 133", "Windows 10/11"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15", "Safari 18", "macOS 10.15"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1", "Safari 18", "iOS 18"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1", "Chrome 131", "iOS 17"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 OPR/115.0.0.0", "Opera 115", "Windows 10/11"},
		{"Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36", "Samsung Internet 26", "Android 14"},
		{"Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36", "Chrome 131", "Android 13"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:128.0) Gecko/20100101 Firefox/128.0", "Firefox 128", "Linux"},
		{"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Chrome 131", "ChromeOS"},
		{"curl/8.4.0", "Desconhecido", "Desconhecido"},
		{"", "Desconhecido", "Desconhecido"},
	}
	for _, c := range cases {
		b, o := ParseUserAgent(c.ua)
		if b != c.browser || o != c.os {
			t.Errorf("ParseUserAgent(%.60q) = %q, %q; want %q, %q", c.ua, b, o, c.browser, c.os)
		}
	}
}

func TestLogBuffer(t *testing.T) {
	b := NewLogBuffer()
	fmt.Fprint(b, "linha 1\nlinha ")
	fmt.Fprint(b, "2\r\nlinha 3\n")
	lines, last := b.Lines(0)
	if last != 3 || len(lines) != 3 || lines[1].Text != "linha 2" || lines[2].Seq != 3 {
		t.Fatalf("linhas = %+v, last %d", lines, last)
	}
	after, _ := b.Lines(2)
	if len(after) != 1 || after[0].Text != "linha 3" {
		t.Fatalf("after 2 = %+v", after)
	}

	for i := 0; i < logBufferSize+10; i++ {
		fmt.Fprintf(b, "x %d\n", i)
	}
	all, last := b.Lines(0)
	if len(all) != logBufferSize {
		t.Fatalf("buffer deveria guardar %d linhas, guardou %d", logBufferSize, len(all))
	}
	if all[0].Seq != last-logBufferSize+1 || all[len(all)-1].Seq != last {
		t.Fatal("ordem do anel incorreta")
	}

	b.Write([]byte(strings.Repeat("a", maxLogLine+5)))
	l, _ := b.Lines(last)
	if len(l) != 1 || len(l[0].Text) != maxLogLine {
		t.Fatal("linha longa sem quebra deveria ser cortada no limite")
	}
}

func TestLogBuffer_Concorrente(t *testing.T) {
	b := NewLogBuffer()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				fmt.Fprintf(b, "g %d\n", i)
				b.Lines(0)
			}
		}()
	}
	wg.Wait()
	if _, last := b.Lines(0); last != 1600 {
		t.Fatalf("last = %d, want 1600", last)
	}
}

func TestAudit(t *testing.T) {
	c := newClock()
	a := NewAudit(c.now)
	a.Record("sala", AuditEvent{Kind: AuditJoin, Actor: "aluno", Name: "Ana"})
	a.Record("", AuditEvent{Kind: AuditJoin})
	ev := a.Events("sala")
	if len(ev) != 1 || !ev[0].At.Equal(c.now()) || ev[0].Name != "Ana" {
		t.Fatalf("eventos = %+v", ev)
	}
	ev[0].Name = "alterado"
	if a.Events("sala")[0].Name != "Ana" {
		t.Fatal("Events deveria devolver cópia")
	}
	for i := 0; i < auditPerRoom+3; i++ {
		a.Record("sala", AuditEvent{Kind: AuditConnect, Detail: fmt.Sprint(i)})
	}
	ev = a.Events("sala")
	if len(ev) != auditPerRoom || ev[len(ev)-1].Detail != fmt.Sprint(auditPerRoom+2) {
		t.Fatal("anel da auditoria incorreto")
	}
	a.Drop("sala")
	if len(a.Events("sala")) != 0 {
		t.Fatal("Drop deveria descartar a sala")
	}
}
