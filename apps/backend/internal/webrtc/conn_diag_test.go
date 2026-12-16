package webrtc

import (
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
