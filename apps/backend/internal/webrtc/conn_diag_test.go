package webrtc

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v3"
)

// describeConnection resume o estado de uma PeerConnection de teste (065/RF-6502): estados da conexão, do ICE, da
// coleta e da sinalização, os candidatos locais e remotos e os pares ICE com estado e "nomeado". Serve para explicar
// um timeout de conexão (#209); a ordem é estável para os logs do CI serem comparáveis.
func describeConnection(pc *webrtc.PeerConnection) string {
	var b strings.Builder
	fmt.Fprintf(&b, "conexão=%s ice=%s coleta=%s sinalização=%s",
		pc.ConnectionState(), pc.ICEConnectionState(), pc.ICEGatheringState(), pc.SignalingState())

	var local, remote, pairs []string
	candidates := map[string]string{}
	var pairStats []webrtc.ICECandidatePairStats
	for _, st := range pc.GetStats() {
		switch v := st.(type) {
		case webrtc.ICECandidateStats:
			desc := fmt.Sprintf("%s %s:%d/%s", v.CandidateType, v.IP, v.Port, v.Protocol)
			candidates[v.ID] = desc
			if v.Type == webrtc.StatsTypeLocalCandidate {
				local = append(local, desc)
			} else {
				remote = append(remote, desc)
			}
		case webrtc.ICECandidatePairStats:
			pairStats = append(pairStats, v)
		}
	}
	for _, p := range pairStats {
		pairs = append(pairs, fmt.Sprintf("%s -> %s estado=%s nomeado=%t",
			candidates[p.LocalCandidateID], candidates[p.RemoteCandidateID], p.State, p.Nominated))
	}
	for _, list := range [][]string{local, remote, pairs} {
		sort.Strings(list)
	}
	fmt.Fprintf(&b, "; candidatos locais=%v; candidatos remotos=%v; pares=%v", local, remote, pairs)
	return b.String()
}

func TestDescribeConnection_ConexaoNova(t *testing.T) {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()

	got := describeConnection(pc)
	for _, want := range []string{"conexão=new", "ice=new", "coleta=new", "sinalização=stable", "candidatos locais=[]", "pares=[]"} {
		if !strings.Contains(got, want) {
			t.Errorf("descrição %q não contém %q", got, want)
		}
	}
}

func TestWaitPCConnected_TimeoutTrazDescricao(t *testing.T) {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()

	err = waitPCConnected(pc, 100*time.Millisecond)
	if err == nil {
		t.Fatal("esperava timeout numa conexão que nunca negociou")
	}
	for _, want := range []string{"timeout (estado new)", "ice=new", "candidatos locais=", "pares="} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("erro %q não contém %q", err.Error(), want)
		}
	}
}

// errNoHostCandidates indica que a SFU não abriu nenhuma porta UDP da faixa do teste: a conexão nunca sairia de
// connecting (#209).
var errNoHostCandidates = errors.New("SDP da SFU sem candidato ICE: nenhuma porta UDP da faixa do teste pôde ser aberta " +
	"(no Windows, veja `netsh int ipv4 show excludedportrange protocol=udp`)")

// checkHostCandidates confere que o SDP da SFU traz ao menos um candidato ICE, para o teste falhar na hora e com a
// causa, em vez de esperar o timeout da conexão (067/RF-6702).
func checkHostCandidates(sdp string) error {
	if !strings.Contains(sdp, "a=candidate:") {
		return errNoHostCandidates
	}
	return nil
}

func TestCheckHostCandidates(t *testing.T) {
	const sdp = "v=0\r\nm=video 9 UDP/TLS/RTP/SAVPF 96\r\n"
	if err := checkHostCandidates(sdp); !errors.Is(err, errNoHostCandidates) {
		t.Errorf("SDP sem candidato: esperava errNoHostCandidates, veio %v", err)
	}
	if err := checkHostCandidates(sdp + "a=candidate:1 1 udp 2130706431 192.168.0.10 20000 typ host\r\n"); err != nil {
		t.Errorf("SDP com candidato: %v", err)
	}
}
