package webrtc

import (
	"sync"
	"time"

	"github.com/pion/rtp"
)

// Encaminhador de vídeo por aluno (059/RF-5911, ADR 0014). Cada aluno tem a sua track de vídeo, alimentada por uma
// camada do professor de cada vez. A SSRC é a da track do aluno (o Pion grava a de cada conexão); a sequência e o
// timestamp são reescritos para continuarem sem saltos quando a camada muda. A troca só acontece no pacote que abre
// um keyframe da camada de destino, e os pacotes das outras camadas não são escritos.

// entryLayer é a camada em que o aluno entra (059/C-5903): corta o pico de 1080p a cada entrada.
const entryLayer = "h"

// layerRank ordena as camadas da menor para a maior; "" (sem simulcast) vale como a de topo.
func layerRank(rid string) int {
	switch rid {
	case "q":
		return 0
	case "h":
		return 1
	default:
		return 2
	}
}

// closestLayer escolhe, entre as camadas disponíveis, a mais próxima da desejada; no empate, a menor. Sem camadas,
// devolve a desejada.
func closestLayer(want string, available map[string]*publisherLayer) string {
	if _, ok := available[want]; ok || len(available) == 0 {
		return want
	}
	best, bestDist := "", -1
	for rid := range available {
		dist := layerRank(rid) - layerRank(want)
		if dist < 0 {
			dist = -dist
		}
		if bestDist < 0 || dist < bestDist || (dist == bestDist && layerRank(rid) < layerRank(best)) {
			best, bestDist = rid, dist
		}
	}
	return best
}

// seqNewer diz se a sequência a vem depois de b, considerando a volta do contador de 16 bits.
func seqNewer(a, b uint16) bool {
	return a != b && a-b < 0x8000
}

// tsNewer diz se o timestamp a vem depois de b, considerando a volta do contador de 32 bits.
func tsNewer(a, b uint32) bool {
	return a != b && a-b < 0x80000000
}

// rtpWriter é onde o encaminhador escreve: a track do aluno, ou um gravador nos testes.
type rtpWriter interface {
	WriteRTP(*rtp.Packet) error
}

// subscriberVideo é o encaminhador de vídeo de um aluno.
type subscriberVideo struct {
	track     rtpWriter
	clockRate uint32

	mu sync.Mutex
	// want é a camada pedida (entrada ou escolha da SFU); target é a mais próxima dela entre as que chegam; current é
	// a camada que o aluno recebe agora (nil antes do primeiro keyframe).
	want    string
	target  string
	current *publisherLayer

	seqOffset uint16
	tsOffset  uint32
	// startSeq é a primeira sequência (de entrada) da camada atual: pacotes reordenados de antes da troca são
	// descartados, porque a sequência deles já foi usada pela camada anterior.
	startSeq uint16
	lastSeq  uint16
	lastTS   uint32
	lastAt   time.Time
	wrote    bool

	out rtp.Packet
}

func newSubscriberVideo(track rtpWriter, clockRate uint32) *subscriberVideo {
	if clockRate == 0 {
		clockRate = videoClockRate
	}
	return &subscriberVideo{track: track, clockRate: clockRate, want: entryLayer}
}

// retarget recalcula a camada de destino entre as disponíveis e diz se o aluno ainda não recebe essa camada (ou
// recebe a de uma publicação anterior): nesse caso o chamador pede keyframe a ela.
func (v *subscriberVideo) retarget(available map[string]*publisherLayer) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.target = closestLayer(v.want, available)
	layer, ok := available[v.target]
	return v.target, ok && layer != v.current
}

// targetRID devolve a camada de destino atual.
func (v *subscriberVideo) targetRID() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.target
}

// writeFrom recebe um pacote da camada layer e o escreve na track do aluno se ele for da camada atual, ou se abrir
// um keyframe da camada de destino (aí a troca acontece). keyStart vem de isKeyFrameStart. Devolve se houve troca.
func (v *subscriberVideo) writeFrom(layer *publisherLayer, pkt *rtp.Packet, keyStart bool, now time.Time) bool {
	v.mu.Lock()
	defer v.mu.Unlock()

	switched := false
	if layer != v.current {
		if layer.rid != v.target || !keyStart {
			return false
		}
		v.switchToLocked(layer, pkt, now)
		switched = true
	} else if seqNewer(v.startSeq, pkt.SequenceNumber) {
		return false
	}

	v.out = *pkt
	v.out.SequenceNumber = pkt.SequenceNumber + v.seqOffset
	v.out.Timestamp = pkt.Timestamp + v.tsOffset
	if !v.wrote || seqNewer(v.out.SequenceNumber, v.lastSeq) {
		v.lastSeq = v.out.SequenceNumber
	}
	if !v.wrote || tsNewer(v.out.Timestamp, v.lastTS) {
		v.lastTS = v.out.Timestamp
		v.lastAt = now
	}
	v.wrote = true
	_ = v.track.WriteRTP(&v.out)
	return switched
}

// switchToLocked passa a camada atual para layer a partir do pacote pkt. A sequência continua da última escrita; o
// timestamp avança o tempo real decorrido desde o último quadro, no mínimo um tique. Na primeira camada, nada é
// reescrito (o aluno recebe os números do professor, como sem simulcast).
func (v *subscriberVideo) switchToLocked(layer *publisherLayer, pkt *rtp.Packet, now time.Time) {
	if v.wrote {
		v.seqOffset = v.lastSeq + 1 - pkt.SequenceNumber
		ticks := uint32(now.Sub(v.lastAt).Seconds() * float64(v.clockRate))
		if ticks == 0 {
			ticks = 1
		}
		v.tsOffset = v.lastTS + ticks - pkt.Timestamp
	}
	v.current = layer
	v.startSeq = pkt.SequenceNumber
}

// stripHeaderExtensions tira as extensões de cabeçalho do pacote do professor: os IDs delas valem só na conexão do
// professor e, na do aluno, apontariam para outras extensões (o TWCC do aluno é gravado depois, pelo interceptor).
func stripHeaderExtensions(pkt *rtp.Packet) {
	pkt.Header.Extension = false
	pkt.Header.ExtensionProfile = 0
	pkt.Header.Extensions = nil
}
