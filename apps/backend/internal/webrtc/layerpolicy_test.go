package webrtc

import (
	"testing"
	"time"

	"github.com/pion/rtcp"
)

// Escolha da camada (059/T5908, C-5903 com a revisão de 2026-12-11).

// simulcastStats são camadas em movimento, com as taxas típicas do perfil de 60 FPS.
func simulcastStats() map[string]layerStats {
	return map[string]layerStats{
		"q": {bitrate: 500_000, fps: 30},
		"h": {bitrate: 2_000_000, fps: 60},
		"f": {bitrate: 5_000_000, fps: 60},
	}
}

// policyRun avalia um aluno a cada 2 s a partir de t0 e devolve a camada e o motivo de cada troca.
type policyRun struct {
	st      *layerPolicyState
	current string
	now     time.Time
}

func newPolicyRun(start string) *policyRun {
	t0 := time.Unix(1_000_000, 0)
	return &policyRun{st: newLayerPolicyState(t0), current: start, now: t0}
}

// step avança 2 s e avalia com os dados de in (in.current é preenchido aqui).
func (p *policyRun) step(in layerInputs) string {
	p.now = p.now.Add(layerEvalInterval)
	in.current = p.current
	if in.layers == nil {
		in.layers = simulcastStats()
	}
	want, reason := decide(p.st, in, p.now)
	p.current = want
	return reason
}

func good() layerInputs {
	return layerInputs{estimate: 8_000_000, hasLoss: true, fractionLost: 0.01, hasReport: true, decodedFPS: 59}
}

func TestDecide_EntraEmHESobeParaFDepoisDe5s(t *testing.T) {
	p := newPolicyRun("h")
	if r := p.step(good()); r != "" { // 2 s
		t.Fatalf("antes de 5 s não sobe; motivo %q", r)
	}
	p.step(good()) // 4 s
	if r := p.step(good()); r != reasonStable || p.current != "f" {
		t.Fatalf("aos 6 s deveria subir para f por estabilidade; camada %s motivo %q", p.current, r)
	}
	for i := 0; i < 10; i++ {
		if r := p.step(good()); r != "" {
			t.Fatalf("em f, com rede boa, fica em f; motivo %q", r)
		}
	}
}

func TestDecide_DesceSoDepoisDeAvaliacoesRuinsSeguidas(t *testing.T) {
	cases := []struct {
		name   string
		bad    layerInputs
		reason string
		needed int
	}{
		{"banda abaixo de 1,1 × a taxa medida", layerInputs{estimate: 5_200_000}, reasonBandwidth, 3},
		{"perda acima de 5%", layerInputs{estimate: 8_000_000, hasLoss: true, fractionLost: 0.08}, reasonLoss, 2},
		{"decodifica menos de 70% do FPS da camada", layerInputs{estimate: 8_000_000, hasReport: true, decodedFPS: 30}, reasonDecode, 2},
		{"congelamento novo", layerInputs{estimate: 8_000_000, newFreezes: 1}, reasonFreeze, 2},
	}
	for _, c := range cases {
		p := newPolicyRun("f")
		if r := p.step(c.bad); r != "" {
			t.Fatalf("%s: uma avaliação ruim não desce; motivo %q", c.name, r)
		}
		p.step(good())
		for i := 1; i < c.needed; i++ {
			if r := p.step(c.bad); r != "" {
				t.Fatalf("%s: %d avaliação(ões) ruim(ns) seguida(s) não descem; motivo %q", c.name, i, r)
			}
		}
		if r := p.step(c.bad); r != c.reason || p.current != "h" {
			t.Fatalf("%s: %d seguidas descem para h com %q; camada %s motivo %q", c.name, c.needed, c.reason, p.current, r)
		}
	}
}

// Ajuste de C-5903 de 2026-12-12: os traços medidos no loadtest. Um só evento de sobrecarga do GCC derruba a
// estimativa para 0,85 × a taxa recebida, e ela volta a subir uns 8% por segundo. O aluno com rede boa não desce em h
// nem depois de subir para f com a estimativa ainda se recuperando.
func TestDecide_UmEventoDeSobrecargaDoGCCNaoDerrubaOAluno(t *testing.T) {
	layers := map[string]layerStats{"q": {bitrate: 510_000, fps: 30}, "h": {bitrate: 1_530_000, fps: 30}, "f": {bitrate: 4_080_000, fps: 30}}
	p := newPolicyRun("h")
	estimates := []float64{8_000_000, 1_370_000, 1_610_000, 1_860_000, 2_170_000, 2_410_000, 2_810_000, 3_300_000,
		3_820_000, 4_490_000, 5_190_000, 6_100_000, 7_100_000, 8_000_000, 8_000_000, 8_000_000}
	for _, est := range estimates {
		if r := p.step(layerInputs{layers: layers, estimate: est}); r != "" && r != reasonStable {
			t.Fatalf("estimativa %.0f se recuperando de uma sobrecarga: não desce; camada %s motivo %q", est, p.current, r)
		}
	}
	if p.current != "f" {
		t.Fatalf("termina em f; camada %s", p.current)
	}
}

// A banda baixa conta quando a estimativa cai ou fica parada.
func TestDecide_BandaBaixaSemSubirDesceDepoisDeTresAvaliacoes(t *testing.T) {
	p := newPolicyRun("f")
	for i, est := range []float64{5_000_000, 4_800_000, 4_800_000} {
		r := p.step(layerInputs{estimate: est})
		if i < 2 && r != "" {
			t.Fatalf("avaliação %d: ainda não desce; motivo %q", i+1, r)
		}
		if i == 2 && (r != reasonBandwidth || p.current != "h") {
			t.Fatalf("estimativa caindo e parada abaixo de 1,1 × a taxa: desce na 3ª; camada %s motivo %q", p.current, r)
		}
	}
}

// Banda baixa e perda na mesma avaliação: vale a perda, que desce em 2 avaliações.
func TestDecide_BandaEPerdaJuntasDescemPelaPerda(t *testing.T) {
	p := newPolicyRun("f")
	both := layerInputs{estimate: 5_000_000, hasLoss: true, fractionLost: 0.08}
	if r := p.step(both); r != "" {
		t.Fatalf("uma avaliação ruim não desce; motivo %q", r)
	}
	if r := p.step(both); r != reasonLoss || p.current != "h" {
		t.Fatalf("banda e perda juntas descem pela perda na 2ª; camada %s motivo %q", p.current, r)
	}
}

// Banda baixa seguida de outra causa: vale a contagem da causa da avaliação atual.
func TestDecide_BandaSeguidaDePerdaDesceNaSegunda(t *testing.T) {
	p := newPolicyRun("f")
	p.step(layerInputs{estimate: 5_200_000})
	if r := p.step(layerInputs{estimate: 8_000_000, hasLoss: true, fractionLost: 0.08}); r != reasonLoss || p.current != "h" {
		t.Fatalf("banda e depois perda descem pela perda; camada %s motivo %q", p.current, r)
	}
}

func TestDecide_TelaParadaNaoContaComoDecodificacaoOuCongelamento(t *testing.T) {
	static := map[string]layerStats{"q": {bitrate: 50_000, fps: 1}, "h": {bitrate: 100_000, fps: 2}, "f": {bitrate: 200_000, fps: 2}}
	p := newPolicyRun("f")
	for i := 0; i < 5; i++ {
		in := layerInputs{layers: static, estimate: 8_000_000, hasReport: true, decodedFPS: 0, newFreezes: 3}
		if r := p.step(in); r != "" {
			t.Fatalf("com a camada abaixo de 10 FPS, FPS baixo e congelamento não descem; motivo %q", r)
		}
	}
}

func TestDecide_EsperaParaSubirDepoisDeDescer(t *testing.T) {
	bad := layerInputs{estimate: 8_000_000, hasLoss: true, fractionLost: 0.2}
	p := newPolicyRun("f")
	p.step(bad)
	p.step(bad) // desce para h por perda
	if p.current != "h" {
		t.Fatalf("deveria ter descido para h, está em %s", p.current)
	}
	// 10 s sem problema (5 avaliações) para subir de novo.
	for i := 0; i < 4; i++ {
		if r := p.step(good()); r != "" {
			t.Fatalf("antes de 10 s estável não sobe; motivo %q", r)
		}
	}
	if r := p.step(good()); r != reasonStable {
		t.Fatalf("depois de 10 s estável deveria subir; motivo %q", r)
	}

	// Máquina fraca: depois de descer por decodificação, a espera é de 30 s.
	weak := layerInputs{estimate: 8_000_000, hasReport: true, decodedFPS: 20}
	p = newPolicyRun("f")
	p.step(weak)
	p.step(weak)
	steps := 0
	for p.current == "h" && steps < 30 {
		p.step(good())
		steps++
	}
	if got := time.Duration(steps) * layerEvalInterval; got != upWaitWeak {
		t.Fatalf("depois de descer por decodificação, subiu em %s, want %s", got, upWaitWeak)
	}
}

func TestDecide_RecuoQuandoASubidaNaoSeSustenta(t *testing.T) {
	bad := layerInputs{estimate: 8_000_000, hasLoss: true, fractionLost: 0.2}
	p := newPolicyRun("h")
	waits := []time.Duration{}
	stableFor := time.Duration(0)
	for round := 0; round < 5; round++ {
		// Sobe quando a espera acaba...
		stableFor = 0
		for p.current == "h" {
			p.step(good())
			stableFor += layerEvalInterval
		}
		waits = append(waits, stableFor)
		// ...e desce logo em seguida (4 s depois).
		p.step(bad)
		p.step(bad)
		if p.current != "h" {
			t.Fatalf("rodada %d: deveria descer para h", round)
		}
	}
	want := []time.Duration{6 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second, 120 * time.Second}
	for i := range want {
		if waits[i] != want[i] {
			t.Fatalf("esperas para subir = %v, want %v (dobra até 120 s)", waits, want)
		}
	}

	// Depois de 60 s sem descida, a espera volta a 10 s: fica em f por 60 s e desce por outro motivo.
	for p.current == "h" {
		p.step(good())
	}
	for i := 0; i < 31; i++ {
		p.step(good())
	}
	p.step(bad)
	p.step(bad)
	stableFor = 0
	for p.current == "h" {
		p.step(good())
		stableFor += layerEvalInterval
	}
	if stableFor != upWaitNormal {
		t.Fatalf("depois de 60 s sem descida a espera volta a %s, foi %s", upWaitNormal, stableFor)
	}
}

func TestDecide_LimitesECamadasIndisponiveis(t *testing.T) {
	bad := layerInputs{estimate: 8_000_000, hasLoss: true, fractionLost: 0.2}
	p := newPolicyRun("q")
	for i := 0; i < 4; i++ {
		if r := p.step(bad); r != "" || p.current != "q" {
			t.Fatalf("em q não há para onde descer; camada %s motivo %q", p.current, r)
		}
	}

	// Sem h: de q sobe direto para f.
	onlyQF := map[string]layerStats{"q": {bitrate: 500_000, fps: 30}, "f": {bitrate: 5_000_000, fps: 60}}
	p = newPolicyRun("q")
	for p.current == "q" {
		in := good()
		in.layers = onlyQF
		p.step(in)
	}
	if p.current != "f" {
		t.Fatalf("sem h, a subida vai para f; foi para %s", p.current)
	}

	// Sem simulcast: a camada única nunca muda.
	single := map[string]layerStats{"": {bitrate: 5_000_000, fps: 60}}
	p = newPolicyRun("")
	for i := 0; i < 20; i++ {
		in := bad
		if i%5 == 0 {
			in = good()
		}
		in.layers = single
		if r := p.step(in); r != "" {
			t.Fatalf("sem simulcast não há troca; motivo %q", r)
		}
	}
}

func TestMeasureLayers_TaxaFPSECamadaParada(t *testing.T) {
	now := time.Unix(2_000_000, 0)
	h, f := &publisherLayer{rid: "h"}, &publisherLayer{rid: "f"}
	samples := map[*publisherLayer]layerCounterSample{}
	h.lastPacket.Store(now.UnixNano())
	f.lastPacket.Store(now.Add(-3 * time.Second).UnixNano())
	measureLayers(map[string]*publisherLayer{"h": h, "f": f}, samples, now)

	h.bytes.Add(500_000)
	h.frames.Add(120)
	later := now.Add(2 * time.Second)
	h.lastPacket.Store(later.UnixNano())
	active, stats := measureLayers(map[string]*publisherLayer{"h": h, "f": f}, samples, later)
	if _, ok := active["f"]; ok {
		t.Fatal("camada sem pacotes há mais de 2 s não está disponível")
	}
	if got := stats["h"]; got.bitrate != 2_000_000 || got.fps != 60 {
		t.Fatalf("h medida = %+v, want 2 Mbps e 60 FPS", got)
	}
}

// RN-5901: a perda de um aluno muda só a camada dele.
func TestEvaluateLayers_UmAlunoRuimNaoMudaOsOutros(t *testing.T) {
	room, _ := roomWithLayers(t, "q", "h", "f")
	students := []string{"bom-1", "bom-2", "ruim"}
	for _, id := range students {
		if _, err := room.createSubscriberOffer(id, "prof"); err != nil {
			t.Fatal(err)
		}
	}
	room.mu.RLock()
	layers := map[string]*publisherLayer{}
	for rid, l := range room.layers {
		layers[rid] = l
	}
	room.mu.RUnlock()

	states := map[string]*layerPolicyState{}
	samples := map[*publisherLayer]layerCounterSample{}
	rates := map[string]uint64{"q": 125_000, "h": 500_000, "f": 1_250_000} // bytes a cada 2 s
	now := time.Now()
	for i := 0; i < 6; i++ {
		for rid, l := range layers {
			l.bytes.Add(rates[rid])
			l.frames.Add(120)
			l.lastPacket.Store(now.UnixNano())
		}
		room.recordReceiverReport("ruim", &rtcp.ReceiverReport{Reports: []rtcp.ReceptionReport{{FractionLost: 64}}}) // 25%
		room.recordReceiverReport("bom-1", &rtcp.ReceiverReport{Reports: []rtcp.ReceptionReport{{FractionLost: 0}}})
		room.evaluateLayers(now, states, samples)
		now = now.Add(layerEvalInterval)
	}

	room.mu.RLock()
	defer room.mu.RUnlock()
	got := map[string]string{}
	for _, id := range students {
		got[id] = room.videos[id].targetRID()
	}
	if got["ruim"] != "q" || room.layerReason["ruim"] != reasonLoss {
		t.Fatalf("o aluno com perda desce para q por perda; está em %s (%q)", got["ruim"], room.layerReason["ruim"])
	}
	for _, id := range []string{"bom-1", "bom-2"} {
		if got[id] != "f" || room.layerReason[id] != reasonStable {
			t.Fatalf("%s sobe para f e não sente o aluno ruim; está em %s (%q)", id, got[id], room.layerReason[id])
		}
	}
}

// RF-5912: a escolha usa só as camadas que estão chegando; a camada que para leva o aluno à mais próxima.
func TestEvaluateLayers_CamadaQueParaLevaAMaisProxima(t *testing.T) {
	room, counter := roomWithLayers(t, "q", "h", "f") // SSRCs 1000, 1001, 1002
	if _, err := room.createSubscriberOffer("aluno-1", "prof"); err != nil {
		t.Fatal(err)
	}
	room.mu.RLock()
	h, q, f := room.layers["h"], room.layers["q"], room.layers["f"]
	room.mu.RUnlock()

	states := map[string]*layerPolicyState{}
	samples := map[*publisherLayer]layerCounterSample{}
	now := time.Now()
	for _, l := range []*publisherLayer{q, f} {
		l.lastPacket.Store(now.UnixNano())
	}
	h.lastPacket.Store(now.Add(-5 * time.Second).UnixNano()) // h parou (ex.: fallback de CPU do professor)
	room.evaluateLayers(now, states, samples)

	room.mu.RLock()
	target, reason := room.videos["aluno-1"].targetRID(), room.layerReason["aluno-1"]
	room.mu.RUnlock()
	if target != "q" || reason != reasonUnavailable {
		t.Fatalf("sem h, o aluno vai para a mais próxima (q, no empate a menor) por indisponibilidade; foi %s (%q)", target, reason)
	}
	if counter.get(1000) != 1 {
		t.Fatalf("a troca deveria pedir keyframe a q; PLIs em q = %d", counter.get(1000))
	}
}
