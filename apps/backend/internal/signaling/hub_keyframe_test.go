package signaling

import "testing"

// 059/T5903 (RF-5908): a entrada ou reentrada de aluno pela sinalização e a oferta ao aluno não pedem keyframe; a SFU
// pede um quando a conexão de mídia do aluno fica connected.
func TestKeyframes_EntradaEAssinaturaNaoPedemKeyframe(t *testing.T) {
	sfu := &keyframeCountingSFU{}
	hub := newHub("sala-kf-059", sfu)
	t.Cleanup(func() { hub.BroadcastRoomClosed() })

	prof := newSessionTestClient(hub, "prof-1", "", RoleProfessor)
	join(t, hub, prof)
	hub.exec(func() { hub.onPublishRequest(prof) })

	for _, id := range []string{"aluno-1", "aluno-2"} {
		aluno := newSessionTestClient(hub, id, "2026ABCD000"+id[len(id)-1:], RoleAluno)
		join(t, hub, aluno)
		hub.exec(func() {
			hub.route(&envelope{client: aluno, msg: WsMessage{Type: TypeSubscribeRequest, Payload: mustMarshal(SubscribeRequestPayload{})}})
		})
	}

	if got := sfu.count(); got != 0 {
		t.Fatalf("pedidos de keyframe = %d, want 0", got)
	}

	// O pedido explícito do aluno (vídeo congelado) continua chegando à SFU.
	hub.exec(func() {
		hub.route(&envelope{client: hub.clients["aluno-1"], msg: WsMessage{Type: TypeRequestKeyFrame}})
	})
	if got := sfu.count(); got != 1 {
		t.Fatalf("request-keyframe do aluno deveria chegar à SFU; pedidos = %d", got)
	}
}
