package signaling

import "testing"

// Correções da revisão do bloco A da 059 (T5905a, #193): o aviso de vídeo ausente que chega com a transmissão pausada
// é tratado na retomada.

func pause(hub *Hub, prof *Client, paused bool) {
	hub.exec(func() {
		hub.route(&envelope{client: prof, msg: WsMessage{Type: TypeStreamPause, Payload: mustMarshal(StreamPauseSendPayload{Paused: paused})}})
	})
}

func TestRenegociacao_AvisoDuranteAPausaETratadoNaRetomada(t *testing.T) {
	hub, prof := publishingHub(t)

	pause(hub, prof, true)
	hub.exec(func() { hub.onVideoMissing() })
	if got := renegotiations(t, mustDrain(prof)); len(got) != 0 {
		t.Fatalf("com a transmissão pausada não pede, veio %+v", got)
	}

	pause(hub, prof, false)
	got := renegotiations(t, mustDrain(prof))
	if len(got) != 1 || got[0].Attempt != 1 {
		t.Fatalf("na retomada deveria pedir a tentativa 1, veio %+v", got)
	}

	// O aviso pendente é consumido: pausar e retomar de novo não repete o pedido.
	pause(hub, prof, true)
	pause(hub, prof, false)
	if got := renegotiations(t, mustDrain(prof)); len(got) != 0 {
		t.Fatalf("o aviso já tratado não deve se repetir, veio %+v", got)
	}
}

func TestRenegociacao_VideoQueChegaDuranteAPausaCancelaOAviso(t *testing.T) {
	hub, prof := publishingHub(t)

	pause(hub, prof, true)
	hub.exec(func() { hub.onVideoMissing() })
	hub.exec(func() { hub.onStreamStarted() })
	pause(hub, prof, false)

	if got := renegotiations(t, mustDrain(prof)); len(got) != 0 {
		t.Fatalf("o vídeo chegou durante a pausa; não deveria pedir, veio %+v", got)
	}
}
