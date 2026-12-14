package webrtc

import "testing"

// Detecção do início de keyframe (059/T5907).

func TestKeyFrame_VP8(t *testing.T) {
	cases := []struct {
		name    string
		payload []byte
		want    bool
	}{
		{"keyframe sem extensões", []byte{0x10, 0x00, 0x00, 0x00}, true},
		{"quadro delta", []byte{0x10, 0x01, 0x00, 0x00}, false},
		{"meio do quadro (S=0)", []byte{0x00, 0x00, 0x00}, false},
		{"outra partição (PID=1)", []byte{0x11, 0x00, 0x00}, false},
		{"PictureID de 7 bits", []byte{0x90, 0x80, 0x05, 0x00}, true},
		{"PictureID de 15 bits", []byte{0x90, 0x80, 0x81, 0x23, 0x00}, true},
		{"PictureID de 15 bits, delta", []byte{0x90, 0x80, 0x81, 0x23, 0x01}, false},
		{"PictureID, TL0PICIDX e TID", []byte{0x90, 0xE0, 0x81, 0x23, 0x07, 0x40, 0x00}, true},
		{"só KEYIDX", []byte{0x90, 0x10, 0x20, 0x00}, true},
		{"extensão cortada", []byte{0x90, 0x80}, false},
		{"vazio", nil, false},
	}
	for _, c := range cases {
		if got := isKeyFrameStart("video/VP8", c.payload); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestKeyFrame_H264(t *testing.T) {
	cases := []struct {
		name    string
		payload []byte
		want    bool
	}{
		{"IDR único", []byte{0x65, 0x88}, true},
		{"SPS único", []byte{0x67, 0x42}, true},
		{"fatia P", []byte{0x41, 0x9a}, false},
		{"STAP-A com SPS e PPS", []byte{0x78, 0x00, 0x02, 0x67, 0x42, 0x00, 0x02, 0x68, 0xce}, true},
		{"STAP-A sem keyframe", []byte{0x78, 0x00, 0x02, 0x06, 0x05, 0x00, 0x02, 0x41, 0x9a}, false},
		{"STAP-A com tamanho errado", []byte{0x78, 0x00, 0x09, 0x67}, false},
		{"FU-A início de IDR", []byte{0x7c, 0x85, 0x88}, true},
		{"FU-A meio de IDR", []byte{0x7c, 0x05, 0x88}, false},
		{"FU-A início de fatia P", []byte{0x7c, 0x81, 0x9a}, false},
		{"FU-A cortado", []byte{0x7c}, false},
		{"vazio", nil, false},
	}
	for _, c := range cases {
		if got := isKeyFrameStart("video/H264", c.payload); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestKeyFrame_CodecDesconhecido(t *testing.T) {
	if isKeyFrameStart("video/AV1", []byte{0x10, 0x00}) {
		t.Fatal("codec sem detecção não deveria abrir keyframe")
	}
}
