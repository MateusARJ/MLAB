package webrtc

import "strings"

// Detecção do início de um keyframe no payload RTP, sem decodificar a imagem (059/RF-5911). O encaminhador por aluno
// só troca de camada num pacote que abre um keyframe, para o aluno nunca receber um quadro que dependa de outro que
// ele não viu (RNF-5903).

// isKeyFrameStart diz se o payload abre um keyframe do codec indicado pelo MimeType.
func isKeyFrameStart(mimeType string, payload []byte) bool {
	switch strings.ToLower(mimeType) {
	case "video/vp8":
		return isVP8KeyFrameStart(payload)
	case "video/h264":
		return isH264KeyFrameStart(payload)
	}
	return false
}

// isVP8KeyFrameStart lê o descritor de payload VP8 (RFC 7741 §4.2): o pacote abre o quadro com S=1 e PID=0, e o
// bit P do cabeçalho do quadro em 0 indica keyframe (RFC 6386 §9.1).
func isVP8KeyFrameStart(p []byte) bool {
	if len(p) == 0 {
		return false
	}
	start := p[0]&0x10 != 0
	partition := p[0] & 0x07
	if !start || partition != 0 {
		return false
	}
	i := 1
	if p[0]&0x80 != 0 { // X: há extensões
		if len(p) <= i {
			return false
		}
		ext := p[i]
		i++
		if ext&0x80 != 0 { // I: PictureID de 7 ou 15 bits
			if len(p) <= i {
				return false
			}
			if p[i]&0x80 != 0 {
				i += 2
			} else {
				i++
			}
		}
		if ext&0x40 != 0 { // L: TL0PICIDX
			i++
		}
		if ext&0x30 != 0 { // T ou K: TID/KEYIDX
			i++
		}
	}
	if len(p) <= i {
		return false
	}
	return p[i]&0x01 == 0
}

// Tipos de NAL do H.264 usados na detecção (RFC 6184).
const (
	h264NALIDR   = 5
	h264NALSPS   = 7
	h264NALSTAPA = 24
	h264NALFUA   = 28
)

// isH264KeyFrameStart reconhece o início de um keyframe H.264: um SPS ou um IDR num NAL único, dentro de um STAP-A,
// ou no primeiro fragmento de um FU-A. O SPS vale como início porque vem antes do IDR no mesmo keyframe.
func isH264KeyFrameStart(p []byte) bool {
	if len(p) == 0 {
		return false
	}
	switch nal := p[0] & 0x1F; nal {
	case h264NALIDR, h264NALSPS:
		return true
	case h264NALSTAPA:
		for i := 1; i+2 <= len(p); {
			size := int(p[i])<<8 | int(p[i+1])
			i += 2
			if size == 0 || i+size > len(p) {
				return false
			}
			if t := p[i] & 0x1F; t == h264NALIDR || t == h264NALSPS {
				return true
			}
			i += size
		}
	case h264NALFUA:
		if len(p) < 2 {
			return false
		}
		return p[1]&0x80 != 0 && p[1]&0x1F == h264NALIDR
	}
	return false
}
