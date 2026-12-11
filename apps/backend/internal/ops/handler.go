package ops

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/MateusARJ/MLAB/apps/backend/internal/auth"
)

// setupTokenPath é a rota em que o processo principal do app desktop pede o token de cadastro (RF-5802). Sem a
// chave de host, de fora da máquina ou sem MLAB_OPS_FILE, a resposta é a de uma página inexistente (RF-5810).
const setupTokenPath = "/auth/ops-token"

// maxBodyBytes limita os corpos JSON do painel.
const maxBodyBytes = 8 * 1024

// msgAccessDenied é a única mensagem de erro de login e PIN (RF-5806 a RF-5808).
const msgAccessDenied = "Acesso negado."

// Config reúne o que o Handler precisa.
type Config struct {
	Credentials    *CredentialStore
	WebDir         string // pasta do bundle do painel (dist-ops), servida só nos caminhos secretos
	TrustForwarded bool   // usar X-Forwarded-For (ngrok/PUBLIC_URL)
	Now            func() time.Time
}

// Handler serve o painel de diagnóstico na frente do handler de "/" (SPA do aluno ou Vite). Tudo o que ele recusa
// passa ao mesmo handler, sem nenhuma diferença na resposta (RF-5810).
type Handler struct {
	cfg     Config
	setup   *SetupTokens
	limiter *IPLimiter
	pre     *PreTokens
	api     http.Handler // rotas autenticadas (service.go); nil = nenhuma
}

// NewHandler cria o handler do painel.
func NewHandler(cfg Config) *Handler {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Handler{
		cfg:     cfg,
		setup:   NewSetupTokens(cfg.Now),
		limiter: NewIPLimiter(cfg.Now),
		pre:     NewPreTokens(cfg.Now),
	}
}

// SetAPI define as rotas autenticadas do painel (`/<painel>/api/*`, exceto login e PIN). O handler recebe a
// requisição com o caminho já sem o prefixo do painel (ex.: `/api/rooms`).
func (h *Handler) SetAPI(api http.Handler) { h.api = api }

// Wrap devolve o handler de "/" com o painel na frente.
func (h *Handler) Wrap(fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.serve(w, r) {
			return
		}
		fallback.ServeHTTP(w, r)
	})
}

// serve trata a requisição se ela for do painel e autorizada; devolve false para cair no fallback.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path == setupTokenPath {
		return h.issueSetupToken(w, r)
	}
	seg, rest := splitFirstSegment(r.URL.Path)
	if seg == "" {
		return false
	}
	if IsLoopback(r) && h.setup.Valid(seg) {
		return h.serveSetup(w, r, seg, rest)
	}
	if panel := h.cfg.Credentials.PanelPath(); panel != "" &&
		subtle.ConstantTimeCompare([]byte(seg), []byte(panel)) == 1 {
		return h.servePanel(w, r, rest)
	}
	return false
}

// splitFirstSegment separa "/abc/def" em "abc" e "/def". Sem barra depois do segmento, rest é "".
func splitFirstSegment(p string) (string, string) {
	if !strings.HasPrefix(p, "/") {
		return "", ""
	}
	p = p[1:]
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[:i], p[i:]
	}
	return p, ""
}

// ── token de cadastro ─────────────────────────────────────────────────────────

func (h *Handler) issueSetupToken(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost || !IsLoopback(r) || !validHostKey(r) {
		return false
	}
	tok, exp, err := h.setup.Issue()
	if err != nil {
		return false
	}
	log.Printf("[ops] token de cadastro emitido (vale até %s)", exp.Format(time.RFC3339))
	writeJSON(w, http.StatusOK, map[string]string{"token": tok, "expires_at": exp.UTC().Format(time.RFC3339)})
	return true
}

// validHostKey compara o header da chave de host com MLAB_HOST_KEY em tempo constante (ADR 0006).
func validHostKey(r *http.Request) bool {
	expected := os.Getenv(auth.HostKeyEnv)
	got := r.Header.Get(auth.HostKeyHeader)
	if expected == "" || got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

// ── cadastro ──────────────────────────────────────────────────────────────────

type setupRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	PIN      string `json:"pin"`
}

func (h *Handler) serveSetup(w http.ResponseWriter, r *http.Request, token, rest string) bool {
	if rest == "/api/setup" {
		if r.Method != http.MethodPost {
			return false
		}
		var req setupRequest
		if !decodeJSON(w, r, &req) {
			return true
		}
		if fe := ValidateSetup(req.Name, req.Password, req.PIN); fe != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fe.Message, "field": fe.Field})
			return true
		}
		if !h.setup.Consume(token) {
			return false
		}
		panel, err := h.cfg.Credentials.Save(req.Name, req.Password, req.PIN)
		if err != nil {
			log.Printf("[ops] falha ao gravar a credencial: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Não foi possível gravar a credencial."})
			return true
		}
		h.pre.Reset()
		log.Printf("[ops] credencial cadastrada (geração %d)", h.cfg.Credentials.Generation())
		writeJSON(w, http.StatusOK, map[string]string{"panel_path": "/" + panel + "/"})
		return true
	}
	return h.servePage(w, r, rest)
}

// ── painel ────────────────────────────────────────────────────────────────────

type loginRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

type pinRequest struct {
	PreToken string `json:"pre_token"`
	PIN      string `json:"pin"`
}

func (h *Handler) servePanel(w http.ResponseWriter, r *http.Request, rest string) bool {
	switch {
	case rest == "/api/login":
		if r.Method != http.MethodPost {
			return false
		}
		h.login(w, r)
		return true
	case rest == "/api/pin":
		if r.Method != http.MethodPost {
			return false
		}
		h.pin(w, r)
		return true
	case strings.HasPrefix(rest, "/api/"):
		if h.api == nil || !h.authorized(r) {
			return false
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = rest
		r2.URL.RawPath = ""
		h.api.ServeHTTP(w, r2)
		return true
	default:
		return h.servePage(w, r, rest)
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	ip := ClientIP(r, h.cfg.TrustForwarded)
	if h.limiter.Blocked(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": msgAccessDenied})
		return
	}
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if !h.cfg.Credentials.VerifyLogin(req.Name, req.Password) {
		h.fail(w, ip, "login")
		return
	}
	tok, err := h.pre.Issue()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": msgAccessDenied})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pre_token": tok, "expires_in": int(preTokenTTL / time.Second)})
}

func (h *Handler) pin(w http.ResponseWriter, r *http.Request) {
	ip := ClientIP(r, h.cfg.TrustForwarded)
	if h.limiter.Blocked(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": msgAccessDenied})
		return
	}
	var req pinRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if !h.pre.Valid(req.PreToken) {
		h.fail(w, ip, "pin")
		return
	}
	if !h.cfg.Credentials.VerifyPIN(req.PIN) {
		h.pre.FailPIN(req.PreToken)
		h.fail(w, ip, "pin")
		return
	}
	if !h.pre.Consume(req.PreToken) {
		h.fail(w, ip, "pin")
		return
	}
	claims := auth.AdminMapClaims(h.cfg.Credentials.Generation())
	tok, err := auth.SignToken(claims)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": msgAccessDenied})
		return
	}
	exp := time.Unix(claims["exp"].(int64), 0).UTC()
	log.Printf("[ops] sessão aberta a partir de %s", ip)
	writeJSON(w, http.StatusOK, map[string]string{"token": tok, "expires_at": exp.Format(time.RFC3339)})
}

// fail registra a falha do IP e responde 401 (ou 429, se a falha causou o bloqueio).
func (h *Handler) fail(w http.ResponseWriter, ip, step string) {
	if h.limiter.Fail(ip) {
		log.Printf("[ops] %s bloqueado por 15 min após tentativas de acesso (%s)", ip, step)
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": msgAccessDenied})
		return
	}
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": msgAccessDenied})
}

// authorized confere o JWT do painel: papel admin e geração atual da credencial (RF-5809, RF-5804).
func (h *Handler) authorized(r *http.Request) bool {
	v := r.Header.Get("Authorization")
	if !strings.HasPrefix(v, "Bearer ") {
		return false
	}
	claims, err := auth.ParseToken(strings.TrimPrefix(v, "Bearer "))
	if err != nil || auth.ClaimRole(claims) != auth.RoleAdmin {
		return false
	}
	gen := h.cfg.Credentials.Generation()
	return gen > 0 && auth.ClaimSessionGeneration(claims) == gen
}

// ── páginas ───────────────────────────────────────────────────────────────────

// servePage serve o bundle do painel: arquivos existentes de WebDir e, para o resto, ops.html. Sem o bundle, cai
// no fallback.
func (h *Handler) servePage(w http.ResponseWriter, r *http.Request, rest string) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if h.cfg.WebDir == "" {
		return false
	}
	root, err := os.OpenRoot(h.cfg.WebDir)
	if err != nil {
		return false
	}
	defer root.Close()

	name := "ops.html"
	if rel := strings.TrimPrefix(path.Clean("/"+rest), "/"); rel != "" && filepath.IsLocal(rel) {
		if info, err := root.Stat(rel); err == nil && !info.IsDir() {
			name = rel
		}
	}
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false
	}
	setPageHeaders(w)
	http.ServeContent(w, r, path.Base(name), info.ModTime(), f)
	return true
}

func setPageHeaders(w http.ResponseWriter) {
	hd := w.Header()
	hd.Set("Cache-Control", "no-store")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("X-Frame-Options", "DENY")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("X-Robots-Tag", "noindex, nofollow")
}

// ── JSON ──────────────────────────────────────────────────────────────────────

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "corpo muito grande"})
			return false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "corpo da requisição inválido"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
