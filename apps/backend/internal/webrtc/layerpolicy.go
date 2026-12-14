package webrtc

import "time"

// Escolha da camada de cada aluno (059/RF-5912, C-5903 com a revisão de 2026-12-11). A SFU avalia cada aluno a cada
// 2 s, com a banda estimada (GCC), a perda do Receiver Report e o quality-report do aluno, comparados com a taxa e o
// FPS medidos de cada camada. O aluno desce depois de 2 avaliações seguidas com problema e sobe por tempo sem
// problema, com recuo quando a subida não se sustenta. Ajuste de 2026-12-12: a banda baixa só conta com a estimativa
// sem subir, e a descida por banda exige 3 avaliações. A decisão de um aluno usa só os dados dele (RN-5901).

const (
	layerEvalInterval = 2 * time.Second
	// layerActiveWindow é o tempo sem pacotes depois do qual uma camada deixa de contar como disponível.
	layerActiveWindow = 2 * time.Second
	// qualityReportMaxAge é a idade máxima de um quality-report para entrar na decisão.
	qualityReportMaxAge = 3 * layerEvalInterval

	downEvaluations = 2
	// bandwidthDownEvaluations: um só evento de sobrecarga do GCC derruba a estimativa para 0,85 × a taxa recebida,
	// e ela leva uns 4 s para voltar acima de 1,1 ×; só a banda baixa por mais tempo que isso faz descer.
	bandwidthDownEvaluations = 3
	bandwidthMargin          = 1.1
	lossLimit                = 0.05
	decodeRatio              = 0.7
	minLayerFPSToJudge       = 10

	firstUpWait   = 5 * time.Second
	upWaitNormal  = 10 * time.Second
	upWaitWeak    = 30 * time.Second
	upWaitMax     = 120 * time.Second
	backoffWindow = 10 * time.Second
	backoffReset  = 60 * time.Second
)

// Motivos de troca de camada (contrato ops-api.md, `layer_reason`).
const (
	reasonBandwidth   = "bandwidth"
	reasonLoss        = "loss"
	reasonDecode      = "decode"
	reasonFreeze      = "freeze"
	reasonStable      = "stable"
	reasonUnavailable = "unavailable"
)

// layerStats é a taxa (bps) e o FPS medidos de uma camada na última janela.
type layerStats struct {
	bitrate float64
	fps     float64
}

// layerInputs são os dados de um aluno numa avaliação.
type layerInputs struct {
	current string                // camada de destino atual do aluno
	layers  map[string]layerStats // camadas disponíveis, com as medições
	// estimate é a banda estimada pelo GCC do aluno, em bps; 0 = sem estimativa.
	estimate     float64
	fractionLost float64
	hasLoss      bool
	decodedFPS   float64
	hasReport    bool
	newFreezes   int64
}

// layerPolicyState é o histórico de decisões de um aluno.
type layerPolicyState struct {
	stableSince time.Time
	downStreak  int
	upWait      time.Duration
	lastUpAt    time.Time
	lastDownAt  time.Time
	// lastEstimate é a banda estimada da avaliação anterior; 0 = nenhuma.
	lastEstimate float64
}

func newLayerPolicyState(now time.Time) *layerPolicyState {
	return &layerPolicyState{stableSince: now, upWait: firstUpWait}
}

// descentReason devolve o motivo para descer nesta avaliação, ou "" sem problema. Com a estimativa subindo
// (estimateRising), a banda baixa não conta: o GCC está se recuperando e não vê congestionamento na taxa atual. A
// banda é a última causa: com outra causa na mesma avaliação, vale a outra, que desce em 2 avaliações.
func descentReason(in layerInputs, estimateRising bool) string {
	cur, ok := in.layers[in.current]
	if !ok {
		return ""
	}
	moving := cur.fps >= minLayerFPSToJudge
	switch {
	case in.hasLoss && in.fractionLost > lossLimit:
		return reasonLoss
	case in.hasReport && moving && in.decodedFPS < decodeRatio*cur.fps:
		return reasonDecode
	case in.newFreezes > 0 && moving:
		return reasonFreeze
	case in.estimate > 0 && cur.bitrate > 0 && in.estimate < bandwidthMargin*cur.bitrate && !estimateRising:
		return reasonBandwidth
	}
	return ""
}

// neighborLayer devolve a camada disponível logo acima (dir > 0) ou abaixo (dir < 0) da atual, ou "".
func neighborLayer(current string, dir int, layers map[string]layerStats) string {
	best := ""
	for rid := range layers {
		d := layerRank(rid) - layerRank(current)
		if d == 0 || (d > 0) != (dir > 0) {
			continue
		}
		if best == "" || abs(layerRank(rid)-layerRank(current)) < abs(layerRank(best)-layerRank(current)) {
			best = rid
		}
	}
	return best
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// decide devolve a camada desejada para o aluno e o motivo da troca; motivo "" mantém a camada.
func decide(st *layerPolicyState, in layerInputs, now time.Time) (string, string) {
	// A espera volta ao normal quando a última subida se sustentou por 60 s, sem descida depois dela.
	if !st.lastUpAt.IsZero() && st.lastUpAt.After(st.lastDownAt) && now.Sub(st.lastUpAt) >= backoffReset && st.upWait > upWaitNormal {
		st.upWait = upWaitNormal
	}

	rising := in.estimate > 0 && st.lastEstimate > 0 && in.estimate > st.lastEstimate
	st.lastEstimate = in.estimate
	if reason := descentReason(in, rising); reason != "" {
		st.stableSince = now
		st.downStreak++
		needed := downEvaluations
		if reason == reasonBandwidth {
			needed = bandwidthDownEvaluations
		}
		if st.downStreak < needed {
			return in.current, ""
		}
		st.downStreak = 0
		lower := neighborLayer(in.current, -1, in.layers)
		if lower == "" {
			return in.current, ""
		}
		base := upWaitNormal
		if reason == reasonDecode || reason == reasonFreeze {
			base = upWaitWeak
		}
		wait := base
		if !st.lastUpAt.IsZero() && now.Sub(st.lastUpAt) < backoffWindow {
			// A subida não se sustentou: a próxima espera dobra, até o máximo.
			wait = 2 * st.upWait
			if wait > upWaitMax {
				wait = upWaitMax
			}
			if wait < base {
				wait = base
			}
		}
		st.upWait = wait
		st.lastDownAt = now
		return lower, reason
	}

	st.downStreak = 0
	if now.Sub(st.stableSince) < st.upWait {
		return in.current, ""
	}
	upper := neighborLayer(in.current, 1, in.layers)
	if upper == "" {
		return in.current, ""
	}
	st.lastUpAt = now
	st.stableSince = now
	if st.upWait < upWaitNormal {
		st.upWait = upWaitNormal
	}
	return upper, reasonStable
}
