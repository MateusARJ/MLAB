package webrtc

import (
	"strings"

	"github.com/pion/webrtc/v3"
)

// O Pion decide o codec de uma track remota pelo payload type do primeiro pacote, procurando entre os codecs de
// áudio e de vídeo (track_remote.checkAndUpdateTrack). Um primeiro pacote estranho na track de vídeo já fez a SFU
// criar a track dos alunos com `audio/PCMU` (issue #187). Estas funções garantem que a track local tenha um codec do
// mesmo tipo da track remota (059/RF-5904).

// kindPrefix devolve o prefixo de MimeType do tipo de mídia ("video/" ou "audio/"), ou "" para tipo desconhecido.
func kindPrefix(kind webrtc.RTPCodecType) string {
	switch kind {
	case webrtc.RTPCodecTypeVideo:
		return "video/"
	case webrtc.RTPCodecTypeAudio:
		return "audio/"
	}
	return ""
}

// isAuxiliaryCodec indica codecs que não carregam mídia própria (retransmissão e redundância).
func isAuxiliaryCodec(mimeType string) bool {
	switch strings.ToLower(mimeType) {
	case "video/rtx", "video/red", "video/ulpfec", "video/flexfec-03", "audio/red", "audio/rtx":
		return true
	}
	return false
}

// resolveTrackCodec devolve o codec da track local: o do primeiro pacote, se for do mesmo tipo da track; senão o
// primeiro codec de mídia negociado do tipo. ok=false quando não há codec do tipo.
func resolveTrackCodec(kind webrtc.RTPCodecType, first webrtc.RTPCodecParameters, negotiated []webrtc.RTPCodecParameters) (webrtc.RTPCodecParameters, bool) {
	prefix := kindPrefix(kind)
	if prefix == "" || strings.HasPrefix(strings.ToLower(first.MimeType), prefix) {
		return first, true
	}
	for _, c := range negotiated {
		mime := strings.ToLower(c.MimeType)
		if strings.HasPrefix(mime, prefix) && !isAuxiliaryCodec(mime) {
			return c, true
		}
	}
	return webrtc.RTPCodecParameters{}, false
}

// payloadTypesOfKind devolve os payload types negociados do tipo da track. Mapa vazio = sem filtro.
func payloadTypesOfKind(kind webrtc.RTPCodecType, negotiated []webrtc.RTPCodecParameters) map[webrtc.PayloadType]bool {
	prefix := kindPrefix(kind)
	allowed := make(map[webrtc.PayloadType]bool)
	if prefix == "" {
		return allowed
	}
	for _, c := range negotiated {
		if strings.HasPrefix(strings.ToLower(c.MimeType), prefix) {
			allowed[c.PayloadType] = true
		}
	}
	return allowed
}

// payloadTypeOf lê o payload type de um pacote RTP bruto; ok=false se o pacote for curto demais.
func payloadTypeOf(pkt []byte) (webrtc.PayloadType, bool) {
	if len(pkt) < 2 {
		return 0, false
	}
	return webrtc.PayloadType(pkt[1] & 0x7f), true
}
