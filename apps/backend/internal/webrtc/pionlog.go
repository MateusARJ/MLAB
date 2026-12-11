package webrtc

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pion/logging"
)

// Avisos internos do Pion no log do backend (059/RF-5901). Sem isto, avisos como "Could not determine PayloadType"
// (que impedem o OnTrack de disparar) ficam invisíveis, porque o logger padrão do Pion só imprime erros.

// pionWarnScopes são os escopos do Pion cujos avisos (Warn) vão para o log. Erros de qualquer escopo vão sempre.
var pionWarnScopes = map[string]bool{"pc": true, "ice": true, "dtls": true, "srtp": true, "sctp": true}

const (
	// pionLogDedupWindow é o intervalo em que a mesma mensagem só sai uma vez (RNF-5904).
	pionLogDedupWindow = 10 * time.Second
	// pionLogMaxChars corta mensagens longas, para nunca levar um SDP inteiro ao log (RNF-5904).
	pionLogMaxChars = 300
	// pionLogMaxKeys limita a memória do deduplicador.
	pionLogMaxKeys = 512
)

// pionLoggerFactory implementa logging.LoggerFactory gravando no log padrão com o prefixo [Pion].
type pionLoggerFactory struct {
	mu     sync.Mutex
	now    func() time.Time
	printf func(format string, args ...any)
	last   map[string]*pionLogEntry
}

type pionLogEntry struct {
	at         time.Time
	suppressed int
}

func newPionLoggerFactory() *pionLoggerFactory {
	return &pionLoggerFactory{now: time.Now, printf: log.Printf, last: make(map[string]*pionLogEntry)}
}

// NewLogger devolve o logger de um escopo do Pion.
func (f *pionLoggerFactory) NewLogger(scope string) logging.LeveledLogger {
	return &pionLogger{factory: f, scope: scope, warn: pionWarnScopes[scope]}
}

// emit grava a linha, a não ser que a mesma mensagem tenha saído há menos de pionLogDedupWindow; nesse caso conta a
// repetição e a informa na próxima vez que a mensagem sair.
func (f *pionLoggerFactory) emit(scope, level, msg string) {
	msg = sanitizePionMessage(msg)
	key := scope + "|" + level + "|" + msg

	f.mu.Lock()
	now := f.now()
	entry, seen := f.last[key]
	if seen && now.Sub(entry.at) < pionLogDedupWindow {
		entry.suppressed++
		f.mu.Unlock()
		return
	}
	suppressed := 0
	if seen {
		suppressed = entry.suppressed
	}
	f.last[key] = &pionLogEntry{at: now}
	if len(f.last) > pionLogMaxKeys {
		for k, e := range f.last {
			if now.Sub(e.at) >= pionLogDedupWindow {
				delete(f.last, k)
			}
		}
	}
	f.mu.Unlock()

	if suppressed > 0 {
		f.printf("[Pion] %s %s: %s (repetida %d vezes nos últimos %s)", scope, level, msg, suppressed, pionLogDedupWindow)
		return
	}
	f.printf("[Pion] %s %s: %s", scope, level, msg)
}

// sanitizePionMessage deixa a mensagem numa linha só e com tamanho limitado.
func sanitizePionMessage(msg string) string {
	msg = strings.Join(strings.Fields(msg), " ")
	if len(msg) > pionLogMaxChars {
		cut := pionLogMaxChars
		for cut > 0 && !utf8.RuneStart(msg[cut]) {
			cut--
		}
		msg = msg[:cut] + "…"
	}
	return msg
}

// pionLogger implementa logging.LeveledLogger: Trace, Debug e Info são descartados.
type pionLogger struct {
	factory *pionLoggerFactory
	scope   string
	warn    bool
}

func (l *pionLogger) Trace(string)          {}
func (l *pionLogger) Tracef(string, ...any) {}
func (l *pionLogger) Debug(string)          {}
func (l *pionLogger) Debugf(string, ...any) {}
func (l *pionLogger) Info(string)           {}
func (l *pionLogger) Infof(string, ...any)  {}

func (l *pionLogger) Warn(msg string) {
	if l.warn {
		l.factory.emit(l.scope, "aviso", msg)
	}
}

func (l *pionLogger) Warnf(format string, args ...any) {
	if l.warn {
		l.factory.emit(l.scope, "aviso", fmt.Sprintf(format, args...))
	}
}

func (l *pionLogger) Error(msg string) {
	l.factory.emit(l.scope, "erro", msg)
}

func (l *pionLogger) Errorf(format string, args ...any) {
	l.factory.emit(l.scope, "erro", fmt.Sprintf(format, args...))
}
