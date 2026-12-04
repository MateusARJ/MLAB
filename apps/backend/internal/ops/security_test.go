package ops

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/MateusARJ/MLAB/apps/backend/internal/auth"
)

// assertFallback confere que a resposta do handler com o painel é idêntica, byte a byte, à do fallback sozinho
// (RF-5810): status, headers e corpo.
func assertFallback(t *testing.T, e *testEnv, method, target string, opts ...reqOpt) {
	t.Helper()
	got := e.do(method, target, nil, opts...)
	want := e.doWith(fallbackSPA(), method, target, nil, opts...)
	if got.Code != want.Code {
		t.Fatalf("%s %s: status %d, fallback %d", method, target, got.Code, want.Code)
	}
	if len(got.Header()) != len(want.Header()) {
		t.Fatalf("%s %s: headers %v, fallback %v", method, target, got.Header(), want.Header())
	}
	for k, v := range want.Header() {
		if g := got.Header().Values(k); len(g) != len(v) || (len(v) > 0 && g[0] != v[0]) {
			t.Fatalf("%s %s: header %s = %v, fallback %v", method, target, k, g, v)
		}
	}
	if !bytes.Equal(got.Body.Bytes(), want.Body.Bytes()) {
		t.Fatalf("%s %s: corpo %q, fallback %q", method, target, got.Body.String(), want.Body.String())
	}
}

func TestOps_RespostasIguaisAoFallback(t *testing.T) {
	e := newTestEnv(t)

	// Antes do cadastro: nenhum caminho existe.
	assertFallback(t, e, "GET", "/qualquer/")
	assertFallback(t, e, "POST", "/qualquer/api/login")

	// Token de cadastro: sem chave, chave errada, método errado, de outro PC ou via proxy.
	assertFallback(t, e, "POST", "/auth/ops-token")
	assertFallback(t, e, "POST", "/auth/ops-token", withHeader(auth.HostKeyHeader, "errada"))
	assertFallback(t, e, "GET", "/auth/ops-token", withHeader(auth.HostKeyHeader, testHostKey))
	assertFallback(t, e, "POST", "/auth/ops-token", withHeader(auth.HostKeyHeader, testHostKey), fromIP("192.168.0.9"))
	assertFallback(t, e, "POST", "/auth/ops-token", withHeader(auth.HostKeyHeader, testHostKey), withHeader("X-Forwarded-For", "8.8.8.8"))

	tok := e.setupToken()
	// Cadastro de outro PC ou via proxy (ngrok, Vite): fallback mesmo com o token certo.
	assertFallback(t, e, "GET", "/"+tok+"/", fromIP("192.168.0.9"))
	assertFallback(t, e, "GET", "/"+tok+"/", withHeader("X-Forwarded-For", "8.8.8.8"))
	assertFallback(t, e, "POST", "/"+tok+"/api/setup", fromIP("192.168.0.9"))
	// Token errado, vencido e substituído.
	assertFallback(t, e, "GET", "/"+tok+"x/")
	e.clock.add(5 * 60e9)
	assertFallback(t, e, "GET", "/"+tok+"/")
	old := e.setupToken()
	_ = e.setupToken()
	assertFallback(t, e, "GET", "/"+old+"/")

	panel := e.register("operador", "senha-muito-forte", "4821")
	// Caminho do painel errado e métodos que o painel não atende.
	assertFallback(t, e, "GET", "/"+panel[:21]+"/")
	assertFallback(t, e, "DELETE", "/"+panel+"/")
	assertFallback(t, e, "GET", "/"+panel+"/api/login")

	// API sem sessão, com sessão inválida e com JWT de outro papel.
	assertFallback(t, e, "GET", "/"+panel+"/api/rooms")
	assertFallback(t, e, "GET", "/"+panel+"/api/rooms", bearer("lixo"))
	profTok, _, _ := auth.SignProfessorToken("prof-1", "Prof")
	assertFallback(t, e, "GET", "/"+panel+"/api/rooms", bearer(profTok))
	alunoTok, _ := auth.SignToken(auth.StudentMapClaims("p1", "Ana", "2025116TADS0001", "sala"))
	assertFallback(t, e, "GET", "/"+panel+"/api/rooms", bearer(alunoTok))
	semSid := auth.AdminMapClaims(1)
	delete(semSid, "sid")
	semSidTok, _ := auth.SignToken(semSid)
	assertFallback(t, e, "GET", "/"+panel+"/api/rooms", bearer(semSidTok))
}

func TestOps_SemBundleCaiNoFallback(t *testing.T) {
	e := newTestEnv(t)
	panel := e.register("operador", "senha-muito-forte", "4821")
	e.h.cfg.WebDir = filepath.Join(t.TempDir(), "nao-existe")
	assertFallback(t, e, "GET", "/"+panel+"/")
}

func TestOps_CorpoGrandeRecusado(t *testing.T) {
	e := newTestEnv(t)
	panel := e.register("operador", "senha-muito-forte", "4821")
	big := map[string]string{"name": string(make([]byte, maxBodyBytes+10)), "password": "x"}
	if rec := e.do("POST", "/"+panel+"/api/login", big); rec.Code != http.StatusRequestEntityTooLarge && rec.Code != http.StatusBadRequest {
		t.Fatalf("corpo grande = %d", rec.Code)
	}
	_ = httptest.NewRecorder
}
