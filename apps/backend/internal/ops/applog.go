package ops

import (
	"bytes"
	"io"
	"os"
)

// appLogMaxBytes é o quanto do fim do log do app do professor é lido por consulta (RF-5836).
const appLogMaxBytes = 1 << 20

// ReadAppLog lê o fim do log do app do professor (mlab-main.log) e devolve as últimas linhas, até logBufferSize,
// com Seq maior que after. Cada linha recebe como Seq a posição em bytes do seu início no arquivo, mais 1: cresce
// com o arquivo sem exigir a leitura dele inteiro. Arquivo ausente ou ilegível devolve uma lista vazia.
func ReadAppLog(path string, after uint64) ([]LogLine, uint64) {
	out := []LogLine{}
	if path == "" {
		return out, 0
	}
	f, err := os.Open(path)
	if err != nil {
		return out, 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return out, 0
	}

	start := info.Size() - appLogMaxBytes
	if start < 0 {
		start = 0
	}
	data := make([]byte, info.Size()-start)
	if _, err := f.ReadAt(data, start); err != nil && err != io.EOF {
		return out, 0
	}

	offset := start
	// Começando no meio do arquivo, a primeira linha está cortada: descarta até a primeira quebra.
	if start > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			return out, 0
		}
		data, offset = data[i+1:], offset+int64(i+1)
	}

	var lines []LogLine
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			break // linha ainda sendo escrita: entra na próxima leitura, já completa
		}
		line, next := data[:i], i+1
		lines = append(lines, LogLine{Seq: uint64(offset) + 1, Text: string(bytes.TrimRight(line, "\r"))})
		data, offset = data[next:], offset+int64(next)
	}
	if len(lines) > logBufferSize {
		lines = lines[len(lines)-logBufferSize:]
	}
	var last uint64
	if len(lines) > 0 {
		last = lines[len(lines)-1].Seq
	}
	for _, l := range lines {
		if l.Seq > after {
			out = append(out, l)
		}
	}
	return out, last
}
