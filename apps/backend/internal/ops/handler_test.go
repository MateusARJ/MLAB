package ops

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MateusARJ/MLAB/apps/backend/internal/auth"
)

const testHostKey = "chave-de-host-de-teste"

// fallbackSPA imita o spaHandler: GET devolve o index; outro método, 404.
func fallbackSPA() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html>SPA do aluno</html>"))
			return
		}
		http.NotFound(w, r)
	})
}

type testEnv struct {
	t       *testing.T
	creds   *CredentialStore
	h       *Handler
	wrapped http.Handler
	clock   *clock
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	t.Setenv("JWT_SECRET", "segredo-jwt-de-teste-0123456789")
	t.Setenv(auth.HostKeyEnv, testHostKey)
	web := t.TempDir()
	_ = os.WriteFile(filepath.Join(web, "ops.html"), []byte("<html>painel</html>"), 0o600)
	_ = os.MkdirAll(filepath.Join(web, "assets"), 0o700)
	_ = os.WriteFile(filepath.Join(web, "assets", "ops.js"), []byte("console.log(1)"), 0o600)
	c := newClock()
	creds := NewCredentialStore(filepath.Join(t.TempDir(), "ops.json"))
	h := NewHandler(Config{Credentials: creds, WebDir: web, Now: c.now})
	h.SetAPI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"path": r.URL.Path})
	}))
	return &testEnv{t: t, creds: creds, h: h, wrapped: h.Wrap(fallbackSPA()), clock: c}
}

type reqOpt func(*http.Request)

func fromIP(ip string) reqOpt       { return func(r *http.Request) { r.RemoteAddr = ip + ":40000" } }
func withHeader(k, v string) reqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }
func bearer(tok string) reqOpt      { return withHeader("Authorization", "Bearer "+tok) }

func (e *testEnv) do(method, target string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	return e.doWith(e.wrapped, method, target, body, opts...)
}

func (e *testEnv) doWith(h http.Handler, method, target string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	r := httptest.NewRequest(method, target, rd)
	r.RemoteAddr = "127.0.0.1:40000"
	for _, o := range opts {
		o(r)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func jsonBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("resposta não é JSON (%d): %s", rec.Code, rec.Body.String())
	}
	return m
}

// setupToken pede o token de cadastro como o app desktop faz.
func (e *testEnv) setupToken() string {
	rec := e.do("POST", "/auth/ops-token", nil, withHeader(auth.HostKeyHeader, testHostKey))
	if rec.Code != http.StatusOK {
		e.t.Fatalf("ops-token = %d %s", rec.Code, rec.Body.String())
	}
	return jsonBody(e.t, rec)["token"].(string)
}

// register cadastra a credencial e devolve o caminho do painel (sem barras).
func (e *testEnv) register(name, password, pin string) string {
	tok := e.setupToken()
	rec := e.do("POST", "/"+tok+"/api/setup", map[string]string{"name": name, "password": password, "pin": pin})
	if rec.Code != http.StatusOK {
		e.t.Fatalf("setup = %d %s", rec.Code, rec.Body.String())
	}
	return strings.Trim(jsonBody(e.t, rec)["panel_path"].(string), "/")
}

// session faz login e PIN e devolve o JWT.
func (e *testEnv) session(panel, name, password, pin string, opts ...reqOpt) string {
	rec := e.do("POST", "/"+panel+"/api/login", map[string]string{"name": name, "password": password}, opts...)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("login = %d %s", rec.Code, rec.Body.String())
	}
	pre := jsonBody(e.t, rec)["pre_token"].(string)
	rec = e.do("POST", "/"+panel+"/api/pin", map[string]string{"pre_token": pre, "pin": pin}, opts...)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("pin = %d %s", rec.Code, rec.Body.String())
	}
	return jsonBody(e.t, rec)["token"].(string)
}

func TestOps_FluxoCompleto(t *testing.T) {
	e := newTestEnv(t)
	panel := e.register("Operador", "senha-muito-forte", "4821")
	if len(panel) != 22 {
		t.Fatalf("caminho do painel = %q", panel)
	}

	if rec := e.do("GET", "/"+panel+"/", nil, fromIP("192.168.0.50")); rec.Code != 200 || !strings.Contains(rec.Body.String(), "painel") ||
		rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("página do painel de outro PC = %d %q", rec.Code, rec.Body.String())
	}
	if rec := e.do("GET", "/"+panel+"/assets/ops.js", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "console.log") {
		t.Fatalf("asset = %d", rec.Code)
	}

	tok := e.session(panel, "  operador ", "senha-muito-forte", "4821", fromIP("192.168.0.50"))
	rec := e.do("GET", "/"+panel+"/api/rooms", nil, bearer(tok))
	if rec.Code != 200 || jsonBody(t, rec)["path"] != "/api/rooms" {
		t.Fatalf("API autenticada = %d %s", rec.Code, rec.Body.String())
	}

	// Renovação (RF-5834): login e PIN com a sessão ainda válida devolvem outro JWT que também vale.
	tok2 := e.session(panel, "operador", "senha-muito-forte", "4821")
	if tok2 == "" {
		t.Fatal("renovação sem token")
	}
	if rec := e.do("GET", "/"+panel+"/api/rooms", nil, bearer(tok2)); rec.Code != 200 {
		t.Fatal("JWT renovado deveria valer")
	}
}

func TestOps_CadastroValidaCampos(t *testing.T) {
	e := newTestEnv(t)
	tok := e.setupToken()
	if rec := e.do("GET", "/"+tok+"/", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "painel") {
		t.Fatalf("página de cadastro = %d", rec.Code)
	}
	rec := e.do("POST", "/"+tok+"/api/setup", map[string]string{"name": "op", "password": "senha-muito-forte", "pin": "1234"})
	if rec.Code != 400 || jsonBody(t, rec)["field"] != "name" {
		t.Fatalf("nome curto = %d %s", rec.Code, rec.Body.String())
	}
	rec = e.do("POST", "/"+tok+"/api/setup", map[string]string{"name": "operador", "password": "senha-muito-forte", "pin": "12a4"})
	if rec.Code != 400 || jsonBody(t, rec)["field"] != "pin" {
		t.Fatalf("PIN inválido = %d", rec.Code)
	}
	// O token segue válido depois de erro de validação, e cai depois do cadastro.
	rec = e.do("POST", "/"+tok+"/api/setup", map[string]string{"name": "operador", "password": "senha-muito-forte", "pin": "1234"})
	if rec.Code != 200 {
		t.Fatalf("cadastro válido = %d", rec.Code)
	}
	assertFallback(t, e, "GET", "/"+tok+"/")
	assertFallback(t, e, "POST", "/"+tok+"/api/setup")
}

func TestOps_PINEBloqueio(t *testing.T) {
	e := newTestEnv(t)
	panel := e.register("operador", "senha-muito-forte", "4821")
	ip := fromIP("10.9.9.9")

	login := func() string {
		rec := e.do("POST", "/"+panel+"/api/login", map[string]string{"name": "operador", "password": "senha-muito-forte"}, ip)
		if rec.Code != 200 {
			t.Fatalf("login = %d", rec.Code)
		}
		return jsonBody(t, rec)["pre_token"].(string)
	}
	pin := func(pre, p string) *httptest.ResponseRecorder {
		return e.do("POST", "/"+panel+"/api/pin", map[string]string{"pre_token": pre, "pin": p}, ip)
	}

	pre := login()
	for i := range 2 {
		if rec := pin(pre, "0000"); rec.Code != 401 || jsonBody(t, rec)["error"] != "Acesso negado." {
			t.Fatalf("PIN errado %d = %d", i+1, rec.Code)
		}
	}
	if rec := pin(pre, "0000"); rec.Code != 401 {
		t.Fatalf("3º PIN errado = %d", rec.Code)
	}
	if rec := pin(pre, "4821"); rec.Code != 401 {
		t.Fatal("depois do 3º erro o pré-PIN não vale nem com o PIN certo")
	}
	// 4 falhas até aqui; a 5ª bloqueia o IP.
	if rec := e.do("POST", "/"+panel+"/api/login", map[string]string{"name": "operador", "password": "errada-errada"}, ip); rec.Code != 429 {
		t.Fatalf("5ª falha = %d, want 429", rec.Code)
	}
	if rec := e.do("POST", "/"+panel+"/api/login", map[string]string{"name": "operador", "password": "senha-muito-forte"}, ip); rec.Code != 429 {
		t.Fatal("IP bloqueado não entra nem com a senha certa")
	}
	// Outro IP segue entrando.
	e.session(panel, "operador", "senha-muito-forte", "4821", fromIP("10.9.9.10"))

	e.clock.add(15 * time.Minute)
	e.session(panel, "operador", "senha-muito-forte", "4821", ip)

	// Pré-PIN vence em 2 min.
	pre = login()
	e.clock.add(2 * time.Minute)
	if rec := pin(pre, "4821"); rec.Code != 401 {
		t.Fatal("pré-PIN vencido não deveria valer")
	}
}

func TestOps_RecadastroDerrubaSessoes(t *testing.T) {
	e := newTestEnv(t)
	p1 := e.register("operador", "senha-muito-forte", "1111")
	tok := e.session(p1, "operador", "senha-muito-forte", "1111")
	p2 := e.register("operador", "outra-senha-forte", "2222")
	if p1 == p2 {
		t.Fatal("recadastro deveria trocar o caminho")
	}
	assertFallback(t, e, "GET", "/"+p1+"/")
	assertFallback(t, e, "GET", "/"+p2+"/api/rooms", bearer(tok))
	e.session(p2, "operador", "outra-senha-forte", "2222")
}

func TestOps_LogSemSegredos(t *testing.T) {
	buf := NewLogBuffer()
	old := log.Writer()
	log.SetOutput(buf)
	defer log.SetOutput(old)

	e := newTestEnv(t)
	tok := e.setupToken()
	rec := e.do("POST", "/"+tok+"/api/setup", map[string]string{"name": "Operador Secreto", "password": "senha-ultra-secreta", "pin": "9731"})
	panel := strings.Trim(jsonBody(t, rec)["panel_path"].(string), "/")
	jwt := e.session(panel, "Operador Secreto", "senha-ultra-secreta", "9731")
	e.do("POST", "/"+panel+"/api/login", map[string]string{"name": "x", "password": "tentativa-errada"})

	lines, _ := buf.Lines(0)
	all := ""
	for _, l := range lines {
		all += l.Text + "\n"
	}
	if all == "" {
		t.Fatal("o fluxo deveria registrar eventos [ops]")
	}
	for _, secret := range []string{"Operador Secreto", "senha-ultra-secreta", "9731", tok, panel, jwt, "tentativa-errada", testHostKey} {
		if strings.Contains(all, secret) {
			t.Fatalf("o log contém um segredo: %q", secret)
		}
	}
}
