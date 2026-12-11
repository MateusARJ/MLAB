package ops

import (
	"bytes"
	"sync"
)

// logBufferSize é quantas linhas do log ficam em memória (RF-5816).
const logBufferSize = 2000

// maxLogLine corta linhas muito longas (ex.: uma linha sem quebra) para o buffer não crescer sem limite.
const maxLogLine = 8 * 1024

// LogLine é uma linha do log com número sequencial.
type LogLine struct {
	Seq  uint64 `json:"seq"`
	Text string `json:"text"`
}

// LogBuffer guarda as últimas linhas do log do backend. É um io.Writer seguro entre goroutines, ligado ao lado da
// saída do log por io.MultiWriter.
type LogBuffer struct {
	mu      sync.Mutex
	lines   []LogLine // anel com até logBufferSize linhas
	start   int       // índice da linha mais antiga
	seq     uint64
	partial []byte
}

// NewLogBuffer cria um buffer vazio.
func NewLogBuffer() *LogBuffer {
	return &LogBuffer{lines: make([]LogLine, 0, logBufferSize)}
}

// Write separa o conteúdo em linhas; um pedaço sem quebra no fim fica guardado até a próxima escrita.
func (b *LogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	data := p
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			b.partial = append(b.partial, data...)
			if len(b.partial) > maxLogLine {
				b.pushLocked(b.partial)
				b.partial = nil
			}
			break
		}
		line := data[:i]
		if len(b.partial) > 0 {
			line = append(b.partial, line...)
			b.partial = nil
		}
		b.pushLocked(bytes.TrimRight(line, "\r"))
		data = data[i+1:]
	}
	return len(p), nil
}

func (b *LogBuffer) pushLocked(line []byte) {
	if len(line) > maxLogLine {
		line = line[:maxLogLine]
	}
	b.seq++
	entry := LogLine{Seq: b.seq, Text: string(line)}
	if len(b.lines) < logBufferSize {
		b.lines = append(b.lines, entry)
		return
	}
	b.lines[b.start] = entry
	b.start = (b.start + 1) % logBufferSize
}

// Lines devolve, em ordem, as linhas com Seq maior que after, e o último Seq gravado.
func (b *LogBuffer) Lines(after uint64) ([]LogLine, uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]LogLine, 0)
	n := len(b.lines)
	for i := 0; i < n; i++ {
		l := b.lines[(b.start+i)%n]
		if l.Seq > after {
			out = append(out, l)
		}
	}
	return out, b.seq
}
