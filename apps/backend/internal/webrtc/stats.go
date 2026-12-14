package webrtc

import (
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v3"
)

// videoClockRate é a taxa do relógio RTP do vídeo, usada para converter o jitter do Receiver Report em ms.
const videoClockRate = 90000

// minBitrateInterval é o intervalo mínimo entre duas amostras de bytes para recalcular o bitrate (058/RF-5815).
const minBitrateInterval = time.Second

// SubscriberStats são as métricas de um aluno, lidas da SFU para o painel de diagnóstico (058/RF-5815). A SFU não
// decodifica a mídia, então não há FPS (C-5809).
type SubscriberStats struct {
	ConnectionState string  `json:"connection_state"`
	RTTMs           float64 `json:"rtt_ms"`
	BitrateKbps     float64 `json:"bitrate_kbps"`
	PacketLoss      float64 `json:"packet_loss"` // fração do último Receiver Report (0 a 1)
	JitterMs        float64 `json:"jitter_ms"`
	// Layer é a camada de vídeo entregue ao aluno ("f", "h", "q"; "f" sem simulcast; "" sem vídeo) e LayerReason o
	// motivo da última troca, ou "" antes da primeira (059/RF-5914).
	Layer       string `json:"layer"`
	LayerReason string `json:"layer_reason"`
}

type receiverSample struct {
	fractionLost float64
	jitterMs     float64
}

type bytesSample struct {
	bytes   uint64
	at      time.Time
	bitrate float64
}

// qualitySample é o último quality-report do aluno, já validado pelo hub (059/RF-5913). newFreezes acumula os
// congelamentos novos até a próxima avaliação de camada.
type qualitySample struct {
	fps         int64
	freezeCount int64
	newFreezes  int64
	at          time.Time
}

// recordQualityReport guarda o quality-report do aluno com mídia ativa; sem conexão de mídia, é ignorado
// (059/C-5910). Um contador de congelamentos menor que o anterior indica conexão nova, e a referência recomeça.
func (r *Room) recordQualityReport(subscriberID string, fps, freezeCount int64, now time.Time) {
	r.mu.RLock()
	_, ok := r.subscribers[subscriberID]
	r.mu.RUnlock()
	if !ok {
		return
	}
	r.statsMu.Lock()
	defer r.statsMu.Unlock()
	prev, had := r.quality[subscriberID]
	next := qualitySample{fps: fps, freezeCount: freezeCount, newFreezes: prev.newFreezes, at: now}
	if had && freezeCount >= prev.freezeCount {
		next.newFreezes += freezeCount - prev.freezeCount
	}
	r.quality[subscriberID] = next
}

// fillQualityInputs completa a avaliação de camada do aluno com a perda do último Receiver Report e o quality-report
// recente, e zera os congelamentos já contados.
func (r *Room) fillQualityInputs(subscriberID string, in *layerInputs, now time.Time) {
	r.statsMu.Lock()
	defer r.statsMu.Unlock()
	if rs, ok := r.receiver[subscriberID]; ok {
		in.fractionLost, in.hasLoss = rs.fractionLost, true
	}
	if q, ok := r.quality[subscriberID]; ok && now.Sub(q.at) <= qualityReportMaxAge {
		in.decodedFPS, in.hasReport, in.newFreezes = float64(q.fps), true, q.newFreezes
		q.newFreezes = 0
		r.quality[subscriberID] = q
	}
}

// recordReceiverReport guarda a perda e o jitter do último Receiver Report de vídeo do aluno.
func (r *Room) recordReceiverReport(subscriberID string, rr *rtcp.ReceiverReport) {
	if len(rr.Reports) == 0 {
		return
	}
	rep := rr.Reports[0]
	r.statsMu.Lock()
	r.receiver[subscriberID] = receiverSample{
		fractionLost: float64(rep.FractionLost) / 256,
		jitterMs:     float64(rep.Jitter) * 1000 / videoClockRate,
	}
	r.statsMu.Unlock()
}

// subscriberStats lê as métricas de todos os alunos da sala.
func (r *Room) subscriberStats(now time.Time) map[string]SubscriberStats {
	r.mu.RLock()
	pcs := make(map[string]*webrtc.PeerConnection, len(r.subscribers))
	layers := make(map[string][2]string, len(r.subscribers))
	for id, pc := range r.subscribers {
		pcs[id] = pc
		layers[id] = [2]string{deliveredLayer(r.videos[id]), r.layerReason[id]}
	}
	r.mu.RUnlock()

	out := make(map[string]SubscriberStats, len(pcs))
	for id, pc := range pcs {
		st := SubscriberStats{ConnectionState: pc.ConnectionState().String(), Layer: layers[id][0], LayerReason: layers[id][1]}
		var sent uint64
		for _, s := range pc.GetStats() {
			switch v := s.(type) {
			case webrtc.ICECandidatePairStats:
				if v.Nominated && v.State == webrtc.StatsICECandidatePairStateSucceeded {
					st.RTTMs = v.CurrentRoundTripTime * 1000
				}
			case webrtc.TransportStats:
				sent = v.BytesSent
			}
		}

		r.statsMu.Lock()
		if rs, ok := r.receiver[id]; ok {
			st.PacketLoss, st.JitterMs = rs.fractionLost, rs.jitterMs
		}
		prev, ok := r.sent[id]
		next := nextBytesSample(prev, ok, sent, now)
		r.sent[id] = next
		st.BitrateKbps = next.bitrate
		r.statsMu.Unlock()

		out[id] = st
	}
	return out
}

// deliveredLayer é a camada que o aluno está recebendo, como o painel mostra: a camada única (sem simulcast) vale
// como "f"; antes do primeiro keyframe, "" (sem vídeo).
func deliveredLayer(v *subscriberVideo) string {
	if v == nil {
		return ""
	}
	v.mu.Lock()
	current := v.current
	v.mu.Unlock()
	if current == nil {
		return ""
	}
	return layerName(current.rid)
}

// nextBytesSample calcula o bitrate enviado (kbps) desde a amostra anterior, com intervalo mínimo de 1 s; antes disso
// mantém o valor anterior. Sem amostra anterior, ou com o contador reiniciado (nova conexão), começa do zero.
func nextBytesSample(prev bytesSample, ok bool, sent uint64, now time.Time) bytesSample {
	switch {
	case !ok || sent < prev.bytes:
		return bytesSample{bytes: sent, at: now}
	case now.Sub(prev.at) >= minBitrateInterval:
		rate := float64(sent-prev.bytes) * 8 / now.Sub(prev.at).Seconds() / 1000
		return bytesSample{bytes: sent, at: now, bitrate: rate}
	default:
		return prev
	}
}

// closeSubscriber fecha e remove a PeerConnection do aluno (058/RF-5820).
func (r *Room) closeSubscriber(subscriberID string) {
	r.mu.Lock()
	// Desarma também os temporizadores da 059, para não sobrarem depois da remoção pelo painel (#193).
	pc, ok := r.removeSubscriberLocked(subscriberID)
	r.mu.Unlock()
	r.dropSubscriberStats(subscriberID)
	if ok {
		_ = pc.Close()
	}
}

// dropSubscriberStats apaga as amostras de métricas do aluno (sob statsMu, nunca junto com r.mu).
func (r *Room) dropSubscriberStats(subscriberID string) {
	r.statsMu.Lock()
	delete(r.receiver, subscriberID)
	delete(r.sent, subscriberID)
	delete(r.quality, subscriberID)
	r.statsMu.Unlock()
}

// SubscriberStats devolve as métricas dos alunos da sala; sala inexistente devolve um mapa vazio.
func (s *SFUService) SubscriberStats(roomID string) map[string]SubscriberStats {
	room, ok := s.getRoom(roomID)
	if !ok {
		return map[string]SubscriberStats{}
	}
	return room.subscriberStats(time.Now())
}

// CloseSubscriber fecha a PeerConnection do aluno removido pelo painel. Sem efeito se a sala ou o aluno não existem.
func (s *SFUService) CloseSubscriber(roomID, subscriberID string) {
	if room, ok := s.getRoom(roomID); ok {
		room.closeSubscriber(subscriberID)
	}
}

// RecordQualityReport repassa o quality-report validado do aluno à escolha de camada da sala (059/RF-5913): o FPS
// decodificado e o total de congelamentos. Sem efeito se a sala não existe.
func (s *SFUService) RecordQualityReport(roomID, subscriberID string, fps, freezeCount int64) {
	if room, ok := s.getRoom(roomID); ok {
		room.recordQualityReport(subscriberID, fps, freezeCount, time.Now())
	}
}
