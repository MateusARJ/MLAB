package ops

import (
	"sync"
	"time"
)

// Bloqueio progressivo (RF-5807, RF-5808, C-5807).
const (
	ipFailWindow   = 15 * time.Minute
	ipFailMax      = 5
	ipBlockFor     = 15 * time.Minute
	preTokenTTL    = 2 * time.Minute
	preTokenPINMax = 3
	preTokenBytes  = 32
)

// IPLimiter conta as falhas de entrada por IP: 5 falhas em 15 minutos bloqueiam o IP por 15 minutos.
type IPLimiter struct {
	now func() time.Time

	mu      sync.Mutex
	fails   map[string][]time.Time
	blocked map[string]time.Time
}

// NewIPLimiter cria o limitador; now permite controlar o relógio nos testes (nil = time.Now).
func NewIPLimiter(now func() time.Time) *IPLimiter {
	if now == nil {
		now = time.Now
	}
	return &IPLimiter{now: now, fails: map[string][]time.Time{}, blocked: map[string]time.Time{}}
}

// Blocked informa se o IP está bloqueado agora.
func (l *IPLimiter) Blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	until, ok := l.blocked[ip]
	if !ok {
		return false
	}
	if l.now().Before(until) {
		return true
	}
	delete(l.blocked, ip)
	return false
}

// Fail registra uma falha do IP e devolve true quando ela causa o bloqueio.
func (l *IPLimiter) Fail(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cut := now.Add(-ipFailWindow)
	kept := l.fails[ip][:0]
	for _, t := range l.fails[ip] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	if len(kept) >= ipFailMax {
		delete(l.fails, ip)
		l.blocked[ip] = now.Add(ipBlockFor)
		return true
	}
	l.fails[ip] = kept
	l.sweepLocked(cut, now)
	return false
}

// sweepLocked remove entradas vencidas para o mapa não crescer sem limite.
func (l *IPLimiter) sweepLocked(cut, now time.Time) {
	if len(l.fails) < 1024 {
		return
	}
	for ip, ts := range l.fails {
		if len(ts) == 0 || !ts[len(ts)-1].After(cut) {
			delete(l.fails, ip)
		}
	}
	for ip, until := range l.blocked {
		if !now.Before(until) {
			delete(l.blocked, ip)
		}
	}
}

// PreTokens guarda os tokens de pré-PIN: emitidos depois de nome e senha certos, valem 2 minutos, uma vez, e caem no
// 3º PIN errado (RF-5806, RF-5807).
type PreTokens struct {
	now func() time.Time

	mu     sync.Mutex
	tokens map[string]*preToken
}

type preToken struct {
	expires  time.Time
	pinFails int
}

// NewPreTokens cria o guarda de pré-PIN; now permite controlar o relógio nos testes (nil = time.Now).
func NewPreTokens(now func() time.Time) *PreTokens {
	if now == nil {
		now = time.Now
	}
	return &PreTokens{now: now, tokens: map[string]*preToken{}}
}

// Issue gera um token de pré-PIN.
func (p *PreTokens) Issue() (string, error) {
	tok, err := randomToken(preTokenBytes)
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	for k, v := range p.tokens {
		if !now.Before(v.expires) {
			delete(p.tokens, k)
		}
	}
	p.tokens[tok] = &preToken{expires: now.Add(preTokenTTL)}
	return tok, nil
}

// Valid informa se o token existe e não venceu.
func (p *PreTokens) Valid(tok string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.getLocked(tok) != nil
}

// Consume descarta o token depois de um PIN certo. Devolve false se ele não era válido.
func (p *PreTokens) Consume(tok string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.getLocked(tok) == nil {
		return false
	}
	delete(p.tokens, tok)
	return true
}

// FailPIN registra um PIN errado e devolve true quando o token foi invalidado (3º erro).
func (p *PreTokens) FailPIN(tok string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.getLocked(tok)
	if t == nil {
		return true
	}
	t.pinFails++
	if t.pinFails >= preTokenPINMax {
		delete(p.tokens, tok)
		return true
	}
	return false
}

// Reset descarta todos os tokens (recadastro).
func (p *PreTokens) Reset() {
	p.mu.Lock()
	p.tokens = map[string]*preToken{}
	p.mu.Unlock()
}

func (p *PreTokens) getLocked(tok string) *preToken {
	t, ok := p.tokens[tok]
	if !ok {
		return nil
	}
	if !p.now().Before(t.expires) {
		delete(p.tokens, tok)
		return nil
	}
	return t
}
