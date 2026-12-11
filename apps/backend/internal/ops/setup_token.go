package ops

import (
	"crypto/subtle"
	"sync"
	"time"
)

// setupTokenTTL é a validade do token de cadastro (RF-5802).
const setupTokenTTL = 5 * time.Minute

// setupTokenBytes gera um token de 43 caracteres base64url (256 bits).
const setupTokenBytes = 32

// SetupTokens guarda o único token de cadastro válido: um token novo invalida o anterior, e cada um vale uma vez por
// até 5 minutos (RF-5802, RF-5803).
type SetupTokens struct {
	now func() time.Time

	mu      sync.Mutex
	token   string
	expires time.Time
}

// NewSetupTokens cria o guarda de tokens; now permite controlar o relógio nos testes (nil = time.Now).
func NewSetupTokens(now func() time.Time) *SetupTokens {
	if now == nil {
		now = time.Now
	}
	return &SetupTokens{now: now}
}

// Issue gera um token novo, invalidando o anterior.
func (s *SetupTokens) Issue() (string, time.Time, error) {
	tok, err := randomToken(setupTokenBytes)
	if err != nil {
		return "", time.Time{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = tok
	s.expires = s.now().Add(setupTokenTTL)
	return tok, s.expires, nil
}

// Valid informa se o token é o atual e não venceu, sem consumi-lo.
func (s *SetupTokens) Valid(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.validLocked(token)
}

// Consume valida e descarta o token. Devolve false se ele não era válido.
func (s *SetupTokens) Consume(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.validLocked(token) {
		return false
	}
	s.token = ""
	return true
}

func (s *SetupTokens) validLocked(token string) bool {
	if s.token == "" || token == "" || !s.now().Before(s.expires) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1
}
