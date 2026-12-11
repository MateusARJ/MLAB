package webrtc

import (
	"testing"
	"time"

	"github.com/pion/webrtc/v3"
)

var negotiatedVideo = []webrtc.RTPCodecParameters{
	{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: "video/rtx", ClockRate: 90000}, PayloadType: 97},
	{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000}, PayloadType: 96},
	{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264, ClockRate: 90000}, PayloadType: 102},
}

var negotiatedAudio = []webrtc.RTPCodecParameters{
	{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, PayloadType: 111},
}

// 059/RF-5904: a track de vídeo que chegou "com PCMU" (issue #187) vira a do codec de vídeo negociado.
func TestResolveTrackCodec_VideoComCodecDeAudio(t *testing.T) {
	pcmu := webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMU, ClockRate: 8000}, PayloadType: 0}

	got, ok := resolveTrackCodec(webrtc.RTPCodecTypeVideo, pcmu, negotiatedVideo)
	if !ok || got.MimeType != webrtc.MimeTypeVP8 || got.PayloadType != 96 {
		t.Fatalf("codec = %+v ok=%v, want VP8/96 (o rtx é ignorado)", got, ok)
	}
}

func TestResolveTrackCodec_MesmoTipoMantem(t *testing.T) {
	h264 := negotiatedVideo[2]
	if got, ok := resolveTrackCodec(webrtc.RTPCodecTypeVideo, h264, negotiatedVideo); !ok || got.MimeType != webrtc.MimeTypeH264 {
		t.Fatalf("vídeo H.264 deveria ficar H.264, veio %+v", got)
	}
	opus := negotiatedAudio[0]
	if got, ok := resolveTrackCodec(webrtc.RTPCodecTypeAudio, opus, negotiatedAudio); !ok || got.MimeType != webrtc.MimeTypeOpus {
		t.Fatalf("áudio Opus deveria ficar Opus, veio %+v", got)
	}
}

func TestResolveTrackCodec_SemCodecDoTipo(t *testing.T) {
	vp8 := negotiatedVideo[1]
	if _, ok := resolveTrackCodec(webrtc.RTPCodecTypeAudio, vp8, negotiatedVideo); ok {
		t.Fatal("áudio com codec de vídeo e sem codec de áudio negociado deveria ser recusado")
	}
}

func TestPayloadTypesOfKind(t *testing.T) {
	all := append(append([]webrtc.RTPCodecParameters{}, negotiatedVideo...), negotiatedAudio...)
	video := payloadTypesOfKind(webrtc.RTPCodecTypeVideo, all)
	if !video[96] || !video[97] || !video[102] || video[111] || video[0] {
		t.Fatalf("PTs de vídeo = %v", video)
	}
	if got := payloadTypesOfKind(webrtc.RTPCodecType(0), all); len(got) != 0 {
		t.Fatalf("tipo desconhecido não filtra, veio %v", got)
	}
}

func TestPayloadTypeOf(t *testing.T) {
	if pt, ok := payloadTypeOf([]byte{0x80, 0xE0, 0, 1}); !ok || pt != 96 {
		t.Fatalf("PT = %d ok=%v, want 96 (bit de marcador ignorado)", pt, ok)
	}
	if _, ok := payloadTypeOf([]byte{0x80}); ok {
		t.Fatal("pacote curto não tem PT")
	}
}

// 059/RF-5905: sem vídeo no prazo depois da conexão, a sala avisa uma vez.
func TestRoom_VigiaDoVideo_AvisaSemVideo(t *testing.T) {
	room := newTestRoom(t)
	restore := setVideoMissingTimeout(30 * time.Millisecond)
	defer restore()

	missing := make(chan string, 2)
	room.mu.Lock()
	room.onVideoMissing = func(id string) { missing <- id }
	room.publisherGen = 1
	room.mu.Unlock()

	room.armVideoWatch(1)

	select {
	case id := <-missing:
		if id != room.id {
			t.Fatalf("sala = %q, want %q", id, room.id)
		}
	case <-time.After(time.Second):
		t.Fatal("o vigia deveria avisar que o vídeo não chegou")
	}
	select {
	case <-missing:
		t.Fatal("o vigia avisa uma vez por conexão")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestRoom_VigiaDoVideo_NaoAvisaComVideoOuPublicacaoNova(t *testing.T) {
	room := newTestRoom(t)
	restore := setVideoMissingTimeout(30 * time.Millisecond)
	defer restore()

	missing := make(chan string, 2)
	room.mu.Lock()
	room.onVideoMissing = func(id string) { missing <- id }
	room.publisherGen = 1
	room.mu.Unlock()

	// Vídeo chegou antes do prazo.
	room.armVideoWatch(1)
	room.mu.Lock()
	room.videoArrived = true
	room.stopVideoWatchLocked()
	room.mu.Unlock()

	// Vigia de uma publicação antiga não dispara na nova.
	room.mu.Lock()
	room.videoArrived = false
	room.mu.Unlock()
	room.armVideoWatch(1)
	room.mu.Lock()
	room.publisherGen = 2
	room.mu.Unlock()

	select {
	case <-missing:
		t.Fatal("não deveria avisar: o vídeo chegou ou a publicação mudou")
	case <-time.After(150 * time.Millisecond):
	}
}

func setVideoMissingTimeout(d time.Duration) func() {
	old := videoMissingTimeout
	videoMissingTimeout = d
	return func() { videoMissingTimeout = old }
}
