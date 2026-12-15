package room

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MateusARJ/MLAB/apps/backend/internal/auth"
)

// anuncioFalso é o nome mDNS "anunciado" nos testes do handler; vazio simula a falta de anúncio.
var anuncioFalso = "mlab.local"

// TestMain impede que o POST /rooms dos testes sonde a rede e ocupe a porta 5353: o claim e a leitura do nome usam
// anuncioFalso. Os testes de mDNS chamam ClaimMDNSName diretamente e não são afetados.
func TestMain(m *testing.M) {
	mdnsClaim = func(string) (string, error) {
		if anuncioFalso == "" {
			return "", errors.New("sem anúncio (teste)")
		}
		return anuncioFalso, nil
	}
	mdnsHost = func() string { return anuncioFalso }
	os.Exit(m.Run())
}

// comAnuncio troca o nome anunciado até o fim do teste.
func comAnuncio(t *testing.T, host string) {
	t.Helper()
	original := anuncioFalso
	anuncioFalso = host
	t.Cleanup(func() { anuncioFalso = original })
}

// TestBuildRoomLinksUsaNomeAnunciado cobre RF-123 e RF-126 da feature 012.
func TestBuildRoomLinksUsaNomeAnunciado(t *testing.T) {
	t.Setenv("NGROK_URL", "")
	t.Setenv("PUBLIC_URL", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("WEB_PORT", "8080")

	h := NewHandler(NewInMemoryStore())
	room := &Room{ProfessorSlug: "silva"}
	ip := getOutboundIP()
	if ip == "" || ip == "127.0.0.1" {
		ip = "localhost"
	}
	ipLink := "http://" + ip + ":8080"

	cases := []struct {
		name, host, wantMDNS, wantLink string
	}{
		{"primeiro professor", "mlab.local", "http://mlab.local:8080", "http://mlab.local:8080"},
		{"segundo professor", "mlab-2.local", "http://mlab-2.local:8080", "http://mlab-2.local:8080"},
		{"sem anúncio", "", "", ipLink},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			comAnuncio(t, tc.host)
			got := h.buildRoomLinks(nil, room)
			if got.MDNSLink != tc.wantMDNS || got.ShortMDNSLink != tc.wantMDNS {
				t.Errorf("mdns_link = %q / short = %q, esperado %q", got.MDNSLink, got.ShortMDNSLink, tc.wantMDNS)
			}
			if got.Link != tc.wantLink {
				t.Errorf("link = %q, esperado %q", got.Link, tc.wantLink)
			}
			if got.IPLink != ipLink {
				t.Errorf("ip_link = %q, esperado %q", got.IPLink, ipLink)
			}
		})
	}

	t.Run("BASE_URL tem precedência no link", func(t *testing.T) {
		comAnuncio(t, "mlab-2.local")
		t.Setenv("BASE_URL", "https://aula.example.com/")
		got := h.buildRoomLinks(nil, room)
		if got.Link != "https://aula.example.com" || got.MDNSLink != "http://mlab-2.local:8080" {
			t.Errorf("link = %q, mdns_link = %q", got.Link, got.MDNSLink)
		}
	})
}

// TestCreateRoomDevolveNomeAnunciado cobre RF-123 e RF-126: a resposta do POST /rooms usa o nome escolhido no
// claim, e sem anúncio não traz mdns_link.
func TestCreateRoomDevolveNomeAnunciado(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")
	t.Setenv("NGROK_URL", "")
	t.Setenv("PUBLIC_URL", "")
	t.Setenv("BASE_URL", "")
	if ip := getOutboundIP(); ip == "" || ip == "127.0.0.1" || ip == "localhost" {
		t.Skip("sem IP de LAN: o claim não é chamado")
	}

	for _, host := range []string{"mlab-2.local", ""} {
		t.Run("anúncio="+host, func(t *testing.T) {
			comAnuncio(t, host)
			mux := http.NewServeMux()
			h := NewHandler(NewInMemoryStore())
			h.RegisterRoutes(mux)
			h.RegisterProtectedRoutes(mux, auth.Middleware)
			token, _, err := auth.SignProfessorToken("prof-mdns", "Professor Silva")
			if err != nil {
				t.Fatal(err)
			}

			req := httptest.NewRequest("POST", "/rooms", bytes.NewReader([]byte(`{"title":"Turma"}`)))
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusCreated {
				t.Fatalf("esperava 201, obteve %d: %s", rec.Code, rec.Body.String())
			}

			var raw map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &raw)
			if host == "" {
				if _, ok := raw["mdns_link"]; ok {
					t.Errorf("sem anúncio, mdns_link não deveria vir: %v", raw)
				}
				if link, _ := raw["link"].(string); link != raw["ip_link"] {
					t.Errorf("sem anúncio, link deveria ser o link por IP: link=%v ip_link=%v", raw["link"], raw["ip_link"])
				}
				return
			}
			if raw["mdns_link"] != "http://"+host+":"+getWebPort() {
				t.Errorf("mdns_link = %v, esperado o nome anunciado %s", raw["mdns_link"], host)
			}
		})
	}
}

func TestSlugify(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"Matemática Básica", "matematica-basica"},
		{"Algoritmos - Turma 04", "algoritmos-turma-04"},
		{"Prof. João Silva", "prof-joao-silva"},
		{"Aulas & Exercícios @ 2026!", "aulas-exercicios-2026"},
		{"", ""},
	}

	for _, c := range cases {
		got := slugify(c.input)
		if got != c.expected {
			t.Errorf("slugify(%q) = %q; want %q", c.input, got, c.expected)
		}
	}
}

func TestRoomLifecycle(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")

	store := NewInMemoryStore()
	handler := NewHandler(store)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	handler.RegisterProtectedRoutes(mux, auth.Middleware)

	profToken, _, err := auth.SignProfessorToken("prof-owner", "Professor Silva")
	if err != nil {
		t.Fatalf("failed to sign professor token: %v", err)
	}

	// 1. Create Room (POST /rooms)
	createReqBody := []byte(`{"title": "Turma Alpha", "max_participants": 2}`)
	req := httptest.NewRequest("POST", "/rooms", bytes.NewReader(createReqBody))
	req.Header.Set("Authorization", "Bearer "+profToken)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rec.Code, rec.Body.String())
	}

	var createResp CreateRoomResponse
	if err := json.NewDecoder(rec.Body).Decode(&createResp); err != nil {
		t.Fatalf("failed to decode CreateRoomResponse: %v", err)
	}
	if createResp.RoomID == "" || createResp.Slug != "turma-alpha/professor-silva" {
		t.Fatalf("expected Slug %q, got %q", "turma-alpha/professor-silva", createResp.Slug)
	}
	if createResp.Status != StatusWaiting {
		t.Errorf("expected status 'waiting', got %s", createResp.Status)
	}

	roomID := createResp.RoomID

	// 2. Get Link (GET /rooms/{roomId}/link)
	linkReq := httptest.NewRequest("GET", "/rooms/"+roomID+"/link", nil)
	linkReq.Header.Set("Authorization", "Bearer "+profToken)
	linkRec := httptest.NewRecorder()
	mux.ServeHTTP(linkRec, linkReq)

	if linkRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for getLink, got %d", linkRec.Code)
	}
	var linkResp LinkResponse
	_ = json.NewDecoder(linkRec.Body).Decode(&linkResp)
	if linkResp.Link == "" {
		t.Error("expected non-empty link in LinkResponse")
	}
	if linkResp.IPLink == "" || linkResp.MDNSLink != "http://mlab.local:"+getWebPort() {
		t.Errorf("expected ip_link and mdns_link with the announced name in LinkResponse: %+v", linkResp)
	}
	if strings.Contains(linkResp.IPLink, "/entrar") || strings.Contains(linkResp.MDNSLink, "/entrar") {
		t.Errorf("expected short root URLs without /entrar, got ip=%q mdns=%q", linkResp.IPLink, linkResp.MDNSLink)
	}

	// 2.1 Get Active Room (GET /rooms/active)
	activeReq := httptest.NewRequest("GET", "/rooms/active", nil)
	activeRec := httptest.NewRecorder()
	mux.ServeHTTP(activeRec, activeReq)
	if activeRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for GET /rooms/active, got %d: %s", activeRec.Code, activeRec.Body.String())
	}
	var activeMap map[string]any
	_ = json.NewDecoder(activeRec.Body).Decode(&activeMap)
	if activeMap["room_id"] != roomID {
		t.Errorf("expected active room_id %q, got %v", roomID, activeMap["room_id"])
	}
	if activeMap["ip_link"] == nil || activeMap["mdns_link"] == nil {
		t.Errorf("expected ip_link and mdns_link in active room response: %+v", activeMap)
	}

	// 3. Student 1 Joins via composite path (POST /rooms/{roomSlug}/{profSlug}/join)
	joinBody := []byte(`{"name": "Aluno 1", "student_id": "2025116TADS0001"}`)
	joinReq := httptest.NewRequest("POST", "/rooms/"+createResp.Slug+"/join", bytes.NewReader(joinBody))
	joinRec := httptest.NewRecorder()
	mux.ServeHTTP(joinRec, joinReq)

	if joinRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for student 1 join, got %d: %s", joinRec.Code, joinRec.Body.String())
	}
	var joinResp JoinResponse
	_ = json.NewDecoder(joinRec.Body).Decode(&joinResp)
	if joinResp.Token == "" || joinResp.ParticipantID == "" {
		t.Error("expected token and participant_id for student")
	}

	// 4. Student 2 Joins (reaches limit 2)
	joinBody2 := []byte(`{"name": "Aluno 2", "student_id": "2025116TADS0002"}`)
	joinReq2 := httptest.NewRequest("POST", "/rooms/"+roomID+"/join", bytes.NewReader(joinBody2))
	joinRec2 := httptest.NewRecorder()
	mux.ServeHTTP(joinRec2, joinReq2)
	if joinRec2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for student 2 join, got %d", joinRec2.Code)
	}

	// 5. Student 3 tries to join -> 429 Too Many Requests
	joinBody3 := []byte(`{"name": "Aluno 3", "student_id": "2025116TADS0003"}`)
	joinReq3 := httptest.NewRequest("POST", "/rooms/"+roomID+"/join", bytes.NewReader(joinBody3))
	joinRec3 := httptest.NewRecorder()
	mux.ServeHTTP(joinRec3, joinReq3)
	if joinRec3.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 TooManyRequests when exceeding max_participants, got %d", joinRec3.Code)
	}

	// 5.1 Student 1 rejoins with the same matrícula (other case) on a full room -> 200 (RN-04, 005/T501)
	rejoinBody := []byte(`{"name": "Aluno 1", "student_id": "2025116tads0001"}`)
	rejoinReq := httptest.NewRequest("POST", "/rooms/"+roomID+"/join", bytes.NewReader(rejoinBody))
	rejoinRec := httptest.NewRecorder()
	mux.ServeHTTP(rejoinRec, rejoinReq)
	if rejoinRec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for a rejoin with the same matrícula on a full room, got %d: %s", rejoinRec.Code, rejoinRec.Body.String())
	}
	if n, _ := store.CountParticipants(context.Background(), roomID); n != 2 {
		t.Errorf("expected the rejoin to replace the previous participant (count 2), got %d", n)
	}

	// 6. Close Room (POST /rooms/{roomId}/close)
	closeReq := httptest.NewRequest("POST", "/rooms/"+roomID+"/close", nil)
	closeReq.Header.Set("Authorization", "Bearer "+profToken)
	closeRec := httptest.NewRecorder()
	mux.ServeHTTP(closeRec, closeReq)

	if closeRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for closeRoom, got %d: %s", closeRec.Code, closeRec.Body.String())
	}

	// 6.1 Check Active Room after close -> 404
	activeAfterCloseReq := httptest.NewRequest("GET", "/rooms/active", nil)
	activeAfterCloseRec := httptest.NewRecorder()
	mux.ServeHTTP(activeAfterCloseRec, activeAfterCloseReq)
	if activeAfterCloseRec.Code != http.StatusNotFound {
		t.Errorf("expected 404 NotFound for GET /rooms/active after close, got %d", activeAfterCloseRec.Code)
	}

	// 7. Student tries to join closed room -> 404 Not Found (link descartado)
	joinReqClosed := httptest.NewRequest("POST", "/rooms/"+roomID+"/join", bytes.NewReader(joinBody))
	joinRecClosed := httptest.NewRecorder()
	mux.ServeHTTP(joinRecClosed, joinReqClosed)
	if joinRecClosed.Code != http.StatusNotFound {
		t.Errorf("expected 404 NotFound when joining closed room, got %d", joinRecClosed.Code)
	}
}

func TestJoinValidation(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")

	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Sala que exige matrícula (padrão): a matrícula vazia é recusada depois da busca da sala (062/RF-6203).
	if err := store.CreateRoom(context.Background(), &Room{ID: "room-123", Slug: "room-123", Status: StatusWaiting, MaxParticipants: 50, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("falha ao criar sala: %v", err)
	}

	// Missing fields
	req := httptest.NewRequest("POST", "/rooms/room-123/join", bytes.NewReader([]byte(`{"name": "", "student_id": ""}`)))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for empty name and student_id, got %d", rec.Code)
	}

	// Invalid student_id formats: exatamente 7 números, 4 letras e 4 números (046/RF-4601)
	invalidIDs := []string{
		"2024091812",       // apenas números
		"RA-101",           // hífen
		"2025116ABCDE0001", // 5 letras (excede limite de 4)
		"TADS20250000",     // letras no início
		"20250000TADS",     // letras no fim
		"   ",              // vazio
		"2025116TADS0",     // 1 número final (caso da issue #134)
		"202511TADS0000",   // 6 números iniciais
		"20251160TADS0000", // 8 números iniciais
		"2025116ADS0000",   // 3 letras
		"2025116TADS00000", // 5 números finais
		"2025116TA1S0000",  // dígito no meio da sigla
	}

	for _, invalidID := range invalidIDs {
		body := bytes.NewReader([]byte(`{"name": "Aluno Teste", "student_id": "` + invalidID + `"}`))
		reqInv := httptest.NewRequest("POST", "/rooms/room-123/join", body)
		recInv := httptest.NewRecorder()
		mux.ServeHTTP(recInv, reqInv)

		if recInv.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request for invalid student_id %q, got %d", invalidID, recInv.Code)
		}
	}

	// Non-existent room with valid student_id
	validBody := bytes.NewReader([]byte(`{"name": "Teste", "student_id": "2025116TADS0000"}`))
	reqNotFound := httptest.NewRequest("POST", "/rooms/room-does-not-exist/join", validBody)
	recNotFound := httptest.NewRecorder()
	mux.ServeHTTP(recNotFound, reqNotFound)

	if recNotFound.Code != http.StatusNotFound {
		t.Errorf("expected 404 Not Found for non-existent room, got %d", recNotFound.Code)
	}
}

// forceInternet fixa o resultado de IsInternetAvailable() até o fim do teste, sem acessar a rede: preenche o cache
// de conectividade (válido por 5 s) e restaura os valores anteriores no Cleanup (013, RF-131).
func forceInternet(t *testing.T, online bool) {
	t.Helper()
	connectivityMu.Lock()
	prevOnline, prevCheck := cachedIsOnline, lastConnectivityCheck
	cachedIsOnline, lastConnectivityCheck = online, time.Now()
	connectivityMu.Unlock()
	t.Cleanup(func() {
		connectivityMu.Lock()
		cachedIsOnline, lastConnectivityCheck = prevOnline, prevCheck
		connectivityMu.Unlock()
	})
}

// joinBySlug cria a sala "uniform-lima-4770/prof-1" no store e faz o join do aluno pelo slug composto. Devolve a
// resposta decodificada e o corpo bruto.
func joinBySlug(t *testing.T) (JoinResponse, string) {
	t.Helper()
	t.Setenv("JWT_SECRET", "test-secret-12345")
	t.Setenv("WS_URL", "ws://localhost:8080")

	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Cria sala diretamente no store
	targetRoom := &Room{
		ID:              "canon-room-uuid-123",
		Slug:            "uniform-lima-4770/prof-1",
		RoomSlug:        "uniform-lima-4770",
		ProfessorSlug:   "prof-1",
		OwnerID:         "prof-1",
		Status:          StatusWaiting,
		MaxParticipants: 50,
		CreatedAt:       time.Now().UTC(),
	}
	if err := store.CreateRoom(context.Background(), targetRoom); err != nil {
		t.Fatalf("falha ao criar sala: %v", err)
	}

	// Aluno ingressa usando o SLUG na URL composta
	joinBody := []byte(`{"name": "Mateus de Araujo", "student_id": "2025116tads0039"}`)
	req := httptest.NewRequest("POST", "/rooms/uniform-lima-4770/prof-1/join", bytes.NewReader(joinBody))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for join via slug, got %d: %s", rec.Code, rec.Body.String())
	}

	raw := rec.Body.String()
	var resp JoinResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("falha ao decodificar JoinResponse: %v", err)
	}
	return resp, raw
}

func TestJoinRoomBySlug(t *testing.T) {
	t.Setenv("STUN_URL", "")
	forceInternet(t, true)

	resp, _ := joinBySlug(t)

	if resp.Token == "" {
		t.Error("esperava token JWT gerado para o aluno")
	}
	if resp.RoomID != "canon-room-uuid-123" {
		t.Errorf("esperava RoomID canon-room-uuid-123, obteve %s", resp.RoomID)
	}
	expectedWs := "ws://localhost:8080/ws/rooms/canon-room-uuid-123/signal"
	if resp.WsURL != expectedWs {
		t.Errorf("esperava WsURL %s, obteve %s", expectedWs, resp.WsURL)
	}
	if len(resp.IceServers) != 1 || len(resp.IceServers[0].URLs) != 1 ||
		resp.IceServers[0].URLs[0] != "stun:stun.l.google.com:19302" {
		t.Errorf("esperava o STUN padrão com internet, obteve %+v", resp.IceServers)
	}

	// A matrícula enviada em minúsculas volta normalizada em maiúsculas no token (046/RF-4602).
	claims, err := auth.ParseToken(resp.Token)
	if err != nil {
		t.Fatalf("token do aluno inválido: %v", err)
	}
	if got := claims["student_id"]; got != "2025116TADS0039" {
		t.Errorf("esperava student_id normalizado 2025116TADS0039, obteve %v", got)
	}
}

// TestJoinIceServers cobre os três ramos de ice_servers no join, sem acessar a rede (013, RF-132; ADR 0005).
func TestJoinIceServers(t *testing.T) {
	cases := []struct {
		name     string
		stunURL  string
		online   bool
		expected []string
	}{
		{"STUN_URL configurada sem internet", "stun:192.168.0.10:3478", false, []string{"stun:192.168.0.10:3478"}},
		{"sem STUN_URL com internet", "", true, []string{"stun:stun.l.google.com:19302"}},
		{"sem STUN_URL sem internet (LAN offline)", "", false, nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("STUN_URL", c.stunURL)
			forceInternet(t, c.online)

			resp, raw := joinBySlug(t)

			if c.expected == nil {
				if len(resp.IceServers) != 0 {
					t.Errorf("esperava ice_servers vazio sem internet, obteve %+v", resp.IceServers)
				}
				if !strings.Contains(raw, `"ice_servers":[]`) {
					t.Errorf("esperava \"ice_servers\":[] no JSON, corpo: %s", raw)
				}
				return
			}
			if len(resp.IceServers) != 1 {
				t.Fatalf("esperava 1 servidor ICE, obteve %+v", resp.IceServers)
			}
			got := resp.IceServers[0].URLs
			if len(got) != len(c.expected) || got[0] != c.expected[0] {
				t.Errorf("esperava urls %v, obteve %v", c.expected, got)
			}
		})
	}
}

func TestCreateRoomFixedSlug(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")
	t.Setenv("BASE_URL", "http://localhost:3000")

	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterProtectedRoutes(mux, auth.Middleware)

	// Gera token de professor sem nome (o slug cai no fallback "professor")
	profClaims := auth.ProfessorMapClaims("prof-123")
	profToken, err := auth.SignToken(profClaims)
	if err != nil {
		t.Fatalf("falha ao assinar token: %v", err)
	}

	// 1. Cria sala
	req := httptest.NewRequest("POST", "/rooms", bytes.NewReader([]byte(`{"title":"Matemática"}`)))
	req.Header.Set("Authorization", "Bearer "+profToken)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp CreateRoomResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode err: %v", err)
	}

	expectedSlug := "matematica/professor"
	if resp.Slug != expectedSlug {
		t.Errorf("esperava slug %q, obteve %q", expectedSlug, resp.Slug)
	}
	expectedLink := "http://localhost:3000"
	if resp.Link != expectedLink {
		t.Errorf("esperava Link %q, obteve %q", expectedLink, resp.Link)
	}

	// 2. Cria novamente com o mesmo professor -> invalida a anterior e cria uma nova sessão
	req2 := httptest.NewRequest("POST", "/rooms", bytes.NewReader([]byte(`{"title":"Matemática"}`)))
	req2.Header.Set("Authorization", "Bearer "+profToken)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", rec2.Code)
	}

	var resp2 CreateRoomResponse
	if err := json.NewDecoder(rec2.Body).Decode(&resp2); err != nil {
		t.Fatalf("decode err: %v", err)
	}

	if resp2.RoomID == resp.RoomID {
		t.Errorf("esperava novo RoomID exclusivo, obteve reuso de %q", resp.RoomID)
	}
	if resp2.Slug != expectedSlug {
		t.Errorf("esperava slug limpo %q, obteve %q", expectedSlug, resp2.Slug)
	}

	// 3. Garante que a sala anterior pelo ID foi deletada ou fechada
	oldRoom, errOld := store.GetRoomByID(context.Background(), resp.RoomID)
	if errOld == nil && oldRoom != nil {
		t.Errorf("esperava sala anterior removida do store, mas foi encontrada: %v", oldRoom)
	}
}

func TestCreateRoomNgrok(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")
	t.Setenv("NGROK_URL", "https://mlab-live.ngrok-free.app")

	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterProtectedRoutes(mux, auth.Middleware)

	profClaims := auth.ProfessorMapClaims("prof-ngrok")
	profToken, err := auth.SignToken(profClaims)
	if err != nil {
		t.Fatalf("falha ao assinar token: %v", err)
	}

	req := httptest.NewRequest("POST", "/rooms", bytes.NewReader([]byte(`{"title":"Matemática"}`)))
	req.Header.Set("Authorization", "Bearer "+profToken)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp CreateRoomResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode err: %v", err)
	}

	expectedLink := "https://mlab-live.ngrok-free.app"
	if resp.Link != expectedLink {
		t.Errorf("esperava Link com ngrok e link %q, obteve %q", expectedLink, resp.Link)
	}
}

func TestGetActiveRoom_Deterministic(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	// Repete várias vezes para expor a ordem aleatória de iteração do map.
	for i := 0; i < 50; i++ {
		store := NewInMemoryStore()
		_ = store.CreateRoom(ctx, &Room{ID: "antiga-waiting", Slug: "a/p", Status: StatusWaiting, CreatedAt: base})
		_ = store.CreateRoom(ctx, &Room{ID: "nova-waiting", Slug: "b/p", Status: StatusWaiting, CreatedAt: base.Add(time.Minute)})
		_ = store.CreateRoom(ctx, &Room{ID: "fechada", Slug: "c/p", Status: StatusClosed, CreatedAt: base.Add(2 * time.Minute)})

		got, err := store.GetActiveRoom(ctx)
		if err != nil || got.ID != "nova-waiting" {
			t.Fatalf("iteração %d: esperado nova-waiting, obtido %+v (err=%v)", i, got, err)
		}

		// 035/RF-3503: reconnecting fica à frente de waiting, mesmo criada antes.
		_ = store.CreateRoom(ctx, &Room{ID: "reconectando", Slug: "e/p", Status: StatusReconnecting, CreatedAt: base.Add(-2 * time.Hour)})
		got, err = store.GetActiveRoom(ctx)
		if err != nil || got.ID != "reconectando" {
			t.Fatalf("iteração %d: esperado reconectando (reconnecting > waiting), obtido %+v (err=%v)", i, got, err)
		}

		_ = store.CreateRoom(ctx, &Room{ID: "transmitindo", Slug: "d/p", Status: StatusPublishing, CreatedAt: base.Add(-time.Hour)})
		got, err = store.GetActiveRoom(ctx)
		if err != nil || got.ID != "transmitindo" {
			t.Fatalf("iteração %d: esperado transmitindo (publishing tem prioridade), obtido %+v (err=%v)", i, got, err)
		}
	}
}

// TestSetSessionStatus cobre RF-3501 e RNF-3501 (035, issue #101): o store registra o status da sessão vindo do hub
// e nunca reabre sala encerrada ou removida.
func TestSetSessionStatus(t *testing.T) {
	ctx := context.Background()
	store := NewInMemoryStore()
	_ = store.CreateRoom(ctx, &Room{ID: "sala", Slug: "aula/prof", RoomSlug: "aula", ProfessorSlug: "prof", Status: StatusWaiting, CreatedAt: time.Now()})

	for _, status := range []Status{StatusPublishing, StatusReconnecting, StatusPublishing, StatusWaiting} {
		if err := store.SetSessionStatus(ctx, "sala", status); err != nil {
			t.Fatalf("SetSessionStatus(%s): %v", status, err)
		}
		got, _ := store.GetRoomByID(ctx, "sala")
		if got.Status != status {
			t.Fatalf("status esperado %s, obtido %s", status, got.Status)
		}
		if got.ClosedAt != nil {
			t.Fatalf("SetSessionStatus não deveria preencher closed_at")
		}
	}

	if err := store.SetSessionStatus(ctx, "sala", StatusClosed); err == nil {
		t.Fatal("SetSessionStatus não deveria aceitar closed")
	}
	if got, _ := store.GetRoomByID(ctx, "sala"); got.Status != StatusWaiting {
		t.Fatalf("closed recusado não deveria alterar a sala, obtido %s", got.Status)
	}

	if err := store.SetSessionStatus(ctx, "inexistente", StatusPublishing); !errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("sala inexistente: esperado ErrRoomNotFound, obtido %v", err)
	}

	// Sala encerrada: o aviso tardio não a reabre nem recria o índice de slug.
	now := time.Now()
	_ = store.UpdateRoomStatus(ctx, "sala", StatusClosed, &now)
	if err := store.SetSessionStatus(ctx, "sala", StatusPublishing); !errors.Is(err, ErrRoomClosed) {
		t.Fatalf("sala encerrada: esperado ErrRoomClosed, obtido %v", err)
	}
	if got, _ := store.GetRoomByID(ctx, "sala"); got.Status != StatusClosed || got.ClosedAt == nil {
		t.Fatalf("sala encerrada não deveria mudar, obtido %+v", got)
	}
	if _, ok := store.(*inMemoryStore).slugIndex["aula/prof"]; ok {
		t.Fatal("o slug da sala encerrada não deveria voltar ao índice")
	}
	if _, err := store.GetActiveRoom(ctx); !errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("sala encerrada não deveria ser ativa, obtido err=%v", err)
	}
}

func TestGetActiveRoom_NoneActive(t *testing.T) {
	store := NewInMemoryStore()
	_ = store.CreateRoom(context.Background(), &Room{ID: "fechada", Slug: "c/p", Status: StatusClosed, CreatedAt: time.Now()})
	if _, err := store.GetActiveRoom(context.Background()); err != ErrRoomNotFound {
		t.Fatalf("expected ErrRoomNotFound, got %v", err)
	}
}

// TestJoinMatriculaConectada cobre RF-2701 e RF-2702 (027, ADR 0010): a matrícula com WebSocket ativo recusa a nova
// entrada com 409, inclusive com a sala cheia; a matrícula só registrada no store (aluno já saiu) entra.
func TestJoinMatriculaConectada(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")

	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	conectadas := map[string]bool{}
	handler.SetStudentConnectedChecker(func(roomID, studentID string) bool {
		return roomID == "sala-027" && conectadas[strings.ToUpper(studentID)]
	})

	sala := &Room{ID: "sala-027", Slug: "sala-027", Status: StatusPublishing, MaxParticipants: 1, CreatedAt: time.Now().UTC()}
	if err := store.CreateRoom(context.Background(), sala); err != nil {
		t.Fatalf("falha ao criar sala: %v", err)
	}

	join := func(studentID string) *httptest.ResponseRecorder {
		body := []byte(`{"name": "Aluno", "student_id": "` + studentID + `"}`)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/rooms/sala-027/join", bytes.NewReader(body)))
		return rec
	}

	// 1. Primeira entrada: matrícula livre.
	if rec := join("2025116TADS0001"); rec.Code != http.StatusOK {
		t.Fatalf("primeira entrada: esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Matrícula conectada (outra caixa) com a sala cheia: 409 com a mensagem, antes do 429.
	conectadas["2025116TADS0001"] = true
	rec := join("2025116tads0001")
	if rec.Code != http.StatusConflict {
		t.Fatalf("matrícula conectada: esperado 409, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["error"] != "Esta matrícula já está conectada nesta transmissão." {
		t.Errorf("mensagem do 409 inesperada: %q", body["error"])
	}
	if n, _ := store.CountParticipants(context.Background(), "sala-027"); n != 1 {
		t.Errorf("o 409 não deveria registrar participante (count %d)", n)
	}

	// 3. Aluno saiu (sem WebSocket): a mesma matrícula entra de novo, mesmo com a sala cheia.
	conectadas["2025116TADS0001"] = false
	if rec := join("2025116TADS0001"); rec.Code != http.StatusOK {
		t.Fatalf("matrícula desconectada: esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
}

// TestJoinSalaEncerrada cobre RF-2901 a RF-2903 (029, RN-08 da 001): sala encerrada recusa o join com 409, antes da
// matrícula conectada, sem registrar participante; sala inexistente segue com 404.
func TestJoinSalaEncerrada(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")

	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// A matrícula consta como conectada: o 409 tem de ser o de sala encerrada (RF-2902).
	handler.SetStudentConnectedChecker(func(string, string) bool { return true })

	sala := &Room{ID: "sala-029", Slug: "sala-029", Status: StatusClosed, MaxParticipants: 50, CreatedAt: time.Now().UTC()}
	if err := store.CreateRoom(context.Background(), sala); err != nil {
		t.Fatalf("falha ao criar sala: %v", err)
	}

	join := func(roomID string) *httptest.ResponseRecorder {
		body := []byte(`{"name": "Aluno", "student_id": "2025116TADS0001"}`)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/rooms/"+roomID+"/join", bytes.NewReader(body)))
		return rec
	}

	rec := join("sala-029")
	if rec.Code != http.StatusConflict {
		t.Fatalf("sala encerrada: esperado 409, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["error"] != "esta transmissão já foi encerrada e o link não está mais disponível" {
		t.Errorf("mensagem do 409 inesperada: %q", body["error"])
	}
	if _, ok := body["token"]; ok {
		t.Error("o 409 não deveria emitir token")
	}
	if n, _ := store.CountParticipants(context.Background(), "sala-029"); n != 0 {
		t.Errorf("o 409 não deveria registrar participante (count %d)", n)
	}

	if rec := join("sala-inexistente"); rec.Code != http.StatusNotFound {
		t.Fatalf("sala inexistente: esperado 404, obtido %d: %s", rec.Code, rec.Body.String())
	}
}

// TestSyncStatusFromSession cobre RF-3501, RF-3502 e RNF-3501 (035, issue #101): o status que o hub muda aparece em
// /info, no join e em /rooms/active; o aviso sobre sala removida não a traz de volta.
func TestSyncStatusFromSession(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")

	originalStop := mdnsStop
	mdnsStop = func() {}
	t.Cleanup(func() { mdnsStop = originalStop })

	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	sala := &Room{
		ID: "sala-035", Slug: "aula/prof", RoomSlug: "aula", ProfessorSlug: "prof", OwnerID: "prof-1",
		Status: StatusWaiting, MaxParticipants: 50, CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateRoom(context.Background(), sala); err != nil {
		t.Fatalf("falha ao criar sala: %v", err)
	}

	request := func(method, path string, body []byte) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: esperado 200, obtido %d: %s", method, path, rec.Code, rec.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}

	for i, status := range []Status{StatusPublishing, StatusReconnecting, StatusPublishing} {
		handler.SyncStatusFromSession("sala-035", status)

		if got := request("GET", "/rooms/sala-035/info", nil)["status"]; got != string(status) {
			t.Errorf("info após %s: status %v", status, got)
		}
		if got := request("GET", "/rooms/aula/prof/info", nil)["status"]; got != string(status) {
			t.Errorf("info por slug após %s: status %v", status, got)
		}
		if got := request("GET", "/rooms/active", nil)["status"]; got != string(status) {
			t.Errorf("rooms/active após %s: status %v", status, got)
		}
		body := fmt.Appendf(nil, `{"name": "Aluno", "student_id": "2025116TADS000%d"}`, i+1)
		if got := request("POST", "/rooms/sala-035/join", body)["room_status"]; got != string(status) {
			t.Errorf("join após %s: room_status %v", status, got)
		}
	}

	// Sala removida (REST close ou hub) e sala inexistente: o aviso tardio é ignorado e o link segue 404.
	handler.CloseRoomFromSession("sala-035")
	handler.SyncStatusFromSession("sala-035", StatusPublishing)
	handler.SyncStatusFromSession("sala-inexistente", StatusReconnecting)
	if _, err := store.GetRoomByID(context.Background(), "sala-035"); !errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("a sala removida não deveria voltar ao store, obtido err=%v", err)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/rooms/sala-035/info", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("info da sala removida: esperado 404, obtido %d", rec.Code)
	}
}

// TestCloseRoomFromSession cobre RF-3301, RF-3302, RNF-3301 e RNF-3302 (033, issue #94): a sala encerrada pelo hub
// de sinalização sai do store e o link deixa de aceitar entradas; o aviso do hub sobre sala já removida pela REST close
// só libera arquivos e não encerra o anúncio mDNS.
func TestCloseRoomFromSession(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")

	paradas := 0
	originalStop := mdnsStop
	mdnsStop = func() { paradas++ }
	t.Cleanup(func() { mdnsStop = originalStop })

	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	sala := &Room{
		ID: "sala-033", Slug: "aula/prof", RoomSlug: "aula", ProfessorSlug: "prof", OwnerID: "prof-1",
		Status: StatusWaiting, MaxParticipants: 50, CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateRoom(context.Background(), sala); err != nil {
		t.Fatalf("falha ao criar sala: %v", err)
	}
	if err := handler.fileStore.Add(&RoomFile{ID: "arq-1", RoomID: "sala-033", Name: "a.pdf", Size: 3, Data: []byte("abc")}); err != nil {
		t.Fatalf("falha ao adicionar arquivo: %v", err)
	}

	request := func(method, path string, body []byte) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader(body)))
		return rec
	}
	joinBody := []byte(`{"name": "Aluno", "student_id": "2025116TADS0001"}`)

	// Antes do encerramento a sala aceita entradas.
	if rec := request("POST", "/rooms/sala-033/join", joinBody); rec.Code != http.StatusOK {
		t.Fatalf("antes do encerramento: esperado 200 no join, obtido %d: %s", rec.Code, rec.Body.String())
	}

	handler.CloseRoomFromSession("sala-033")

	if _, err := store.GetRoomByID(context.Background(), "sala-033"); !errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("a sala deveria ter saído do store, obtido err=%v", err)
	}
	if n := len(handler.fileStore.List("sala-033")); n != 0 {
		t.Errorf("os arquivos da sala deveriam ter sido liberados, restam %d", n)
	}
	if paradas != 1 {
		t.Errorf("o anúncio mDNS deveria ter sido encerrado uma vez, obtido %d", paradas)
	}

	casos := []struct {
		nome, method, path string
		body               []byte
	}{
		{"join por id", "POST", "/rooms/sala-033/join", joinBody},
		{"join por slug", "POST", "/rooms/aula/prof/join", joinBody},
		{"info por id", "GET", "/rooms/sala-033/info", nil},
		{"info por slug", "GET", "/rooms/aula/prof/info", nil},
		{"sala ativa", "GET", "/rooms/active", nil},
	}
	for _, c := range casos {
		if rec := request(c.method, c.path, c.body); rec.Code != http.StatusNotFound {
			t.Errorf("%s após o encerramento pelo hub: esperado 404, obtido %d: %s", c.nome, rec.Code, rec.Body.String())
		}
	}

	// Repetição (aviso do hub depois da REST close) e sala inexistente: sem falha e sem encerrar o mDNS de novo.
	handler.CloseRoomFromSession("sala-033")
	handler.CloseRoomFromSession("sala-inexistente")
	if paradas != 1 {
		t.Errorf("sala já removida não deveria encerrar o anúncio mDNS (paradas=%d)", paradas)
	}

	// Sala nova aberta depois não é afetada pelo aviso atrasado da sala antiga.
	nova := &Room{ID: "sala-nova", Slug: "outra/prof", Status: StatusWaiting, MaxParticipants: 50, CreatedAt: time.Now().UTC()}
	_ = store.CreateRoom(context.Background(), nova)
	handler.CloseRoomFromSession("sala-033")
	if got, err := store.GetRoomByID(context.Background(), "sala-nova"); err != nil || got.Status != StatusWaiting {
		t.Errorf("a sala nova não deveria ser afetada, obtido %+v (err=%v)", got, err)
	}
	if paradas != 1 {
		t.Errorf("o aviso atrasado não deveria encerrar o mDNS da sala nova (paradas=%d)", paradas)
	}
}

// TestJoinModeracao cobre RF-5822 e RF-5825 (058): matrícula ou IP banidos → 403 de remoção; sala trancada → 403 de
// entrada fechada; os dois antes do 409 da matrícula em uso; entrada aceita vai para a auditoria com IP e navegador.
func TestJoinModeracao(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-12345")

	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	var banned, locked bool
	var gotIP string
	handler.SetModerationChecker(func(roomID, studentID, ip string) (bool, bool) {
		gotIP = ip
		return banned, locked
	})
	handler.SetStudentConnectedChecker(func(string, string) bool { return true })
	handler.SetClientIP(func(r *http.Request) string { return "10.1.2.3" })
	type entrada struct{ room, name, sid, ip, ua string }
	var audits []entrada
	var refused []string
	handler.SetJoinAudit(func(roomID, kind, name, studentID, ip, ua, detail string) {
		if kind == "refused" {
			refused = append(refused, detail)
			return
		}
		audits = append(audits, entrada{roomID, name, studentID, ip, ua})
	})

	sala := &Room{ID: "sala-058", Slug: "sala-058", Status: StatusPublishing, MaxParticipants: 10, CreatedAt: time.Now().UTC()}
	if err := store.CreateRoom(context.Background(), sala); err != nil {
		t.Fatal(err)
	}
	join := func() (*httptest.ResponseRecorder, string) {
		req := httptest.NewRequest("POST", "/rooms/sala-058/join", bytes.NewReader([]byte(`{"name": "Ana", "student_id": "2025116TADS0001"}`)))
		req.Header.Set("User-Agent", "Navegador/1.0")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var body map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec, body["error"]
	}

	banned, locked = true, true
	if rec, msg := join(); rec.Code != http.StatusForbidden || msg != "Você foi removido pelo moderador da transmissão." {
		t.Fatalf("banido: %d %q", rec.Code, msg)
	}
	if gotIP != "10.1.2.3" {
		t.Fatalf("o IP do join deveria vir do resolvedor, veio %q", gotIP)
	}
	banned = false
	if rec, msg := join(); rec.Code != http.StatusForbidden || msg != "A entrada nesta transmissão está fechada no momento." {
		t.Fatalf("trancada: %d %q", rec.Code, msg)
	}
	locked = false
	if rec, _ := join(); rec.Code != http.StatusConflict {
		t.Fatalf("sem moderação vale o 409 da matrícula em uso, veio %d", rec.Code)
	}
	if n, _ := store.CountParticipants(context.Background(), "sala-058"); n != 0 || len(audits) != 0 {
		t.Fatalf("recusas não registram participante nem entrada (count %d, audits %d)", n, len(audits))
	}
	// 058/RF-5840: as recusas entram na auditoria com o motivo.
	if strings.Join(refused, "|") != "matrícula ou IP banidos|sala trancada|matrícula já conectada" {
		t.Fatalf("recusas auditadas = %v", refused)
	}

	handler.SetStudentConnectedChecker(func(string, string) bool { return false })
	if rec, _ := join(); rec.Code != http.StatusOK {
		t.Fatalf("entrada liberada: %d", rec.Code)
	}
	if len(audits) != 1 || audits[0] != (entrada{"sala-058", "Ana", "2025116TADS0001", "10.1.2.3", "Navegador/1.0"}) {
		t.Fatalf("auditoria = %+v", audits)
	}
}

// TestListActiveRooms (058/RF-5813): só salas não encerradas, da mais nova à mais antiga, como cópias.
func TestListActiveRooms(t *testing.T) {
	store := NewInMemoryStore()
	ctx := context.Background()
	base := time.Now().UTC()
	for i, st := range []Status{StatusWaiting, StatusClosed, StatusPublishing} {
		r := &Room{ID: fmt.Sprintf("r%d", i), Slug: fmt.Sprintf("s%d", i), Status: st, MaxParticipants: 5, CreatedAt: base.Add(time.Duration(i) * time.Minute)}
		if err := store.CreateRoom(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	rooms, err := store.ListActiveRooms(ctx)
	if err != nil || len(rooms) != 2 || rooms[0].ID != "r2" || rooms[1].ID != "r0" {
		t.Fatalf("ListActiveRooms = %+v, %v", rooms, err)
	}
	rooms[0].Title = "alterado"
	again, _ := store.ListActiveRooms(ctx)
	if again[0].Title == "alterado" {
		t.Fatal("ListActiveRooms deveria devolver cópias")
	}
}

// salaComPolitica monta handler, mux com as rotas públicas e protegidas e uma sala do professor "prof-062".
func salaComPolitica(t *testing.T) (Store, *Handler, *http.ServeMux, string) {
	t.Helper()
	t.Setenv("JWT_SECRET", "test-secret-12345")
	store := NewInMemoryStore()
	handler := NewHandler(store)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	handler.RegisterProtectedRoutes(mux, auth.Middleware)
	sala := &Room{ID: "sala-062", Slug: "sala-062", OwnerID: "prof-062", Status: StatusWaiting, MaxParticipants: 50, CreatedAt: time.Now().UTC()}
	if err := store.CreateRoom(context.Background(), sala); err != nil {
		t.Fatalf("falha ao criar sala: %v", err)
	}
	token, _, err := auth.SignProfessorToken("prof-062", "Professora")
	if err != nil {
		t.Fatalf("falha ao assinar token: %v", err)
	}
	return store, handler, mux, token
}

func putJoinPolicy(mux *http.ServeMux, roomID, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("PUT", "/rooms/"+roomID+"/join-policy", strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func joinSala(mux *http.ServeMux, roomID, name, studentID string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"name": name, "student_id": studentID})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/rooms/"+roomID+"/join", bytes.NewReader(body)))
	return rec
}

func infoStudentIDRequired(t *testing.T, mux *http.ServeMux, roomID string) bool {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/rooms/"+roomID+"/info", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("info: esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	v, ok := body["student_id_required"].(bool)
	if !ok {
		t.Fatalf("info sem student_id_required booleano: %s", rec.Body.String())
	}
	return v
}

// TestJoinPolicyRota cobre RF-6201 e RF-6202 (062, ADR 0016): o info começa exigindo a matrícula, só o professor
// dono altera a opção e o info reflete o valor gravado.
func TestJoinPolicyRota(t *testing.T) {
	_, _, mux, token := salaComPolitica(t)

	if !infoStudentIDRequired(t, mux, "sala-062") {
		t.Fatal("a sala nova deveria exigir matrícula")
	}

	outroProf, _, _ := auth.SignProfessorToken("outro-prof", "Outro")
	aluno, _ := auth.SignToken(auth.StudentMapClaims("p1", "Aluno", "2025116TADS0001", "sala-062"))

	casos := []struct {
		nome   string
		room   string
		token  string
		body   string
		status int
	}{
		{"sem token", "sala-062", "", `{"student_id_required": false}`, http.StatusUnauthorized},
		{"aluno", "sala-062", aluno, `{"student_id_required": false}`, http.StatusForbidden},
		{"outro professor", "sala-062", outroProf, `{"student_id_required": false}`, http.StatusForbidden},
		{"corpo inválido", "sala-062", token, `{`, http.StatusBadRequest},
		{"sem o campo", "sala-062", token, `{}`, http.StatusBadRequest},
		{"sala inexistente", "nao-existe", token, `{"student_id_required": false}`, http.StatusNotFound},
	}
	for _, c := range casos {
		if rec := putJoinPolicy(mux, c.room, c.token, c.body); rec.Code != c.status {
			t.Errorf("%s: esperado %d, obtido %d: %s", c.nome, c.status, rec.Code, rec.Body.String())
		}
	}
	if !infoStudentIDRequired(t, mux, "sala-062") {
		t.Fatal("chamadas recusadas não deveriam liberar a entrada sem matrícula")
	}

	rec := putJoinPolicy(mux, "sala-062", token, `{"student_id_required": false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("dono: esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var resp JoinPolicyResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.StudentIDRequired {
		t.Errorf("resposta deveria trazer student_id_required=false: %s", rec.Body.String())
	}
	if infoStudentIDRequired(t, mux, "sala-062") {
		t.Fatal("info deveria refletir a entrada sem matrícula liberada")
	}

	if rec := putJoinPolicy(mux, "sala-062", token, `{"student_id_required": true}`); rec.Code != http.StatusOK {
		t.Fatalf("religar: esperado 200, obtido %d", rec.Code)
	}
	if !infoStudentIDRequired(t, mux, "sala-062") {
		t.Fatal("info deveria voltar a exigir matrícula")
	}
}

// TestJoinPolicySalaEncerrada cobre o 409 da RF-6202: sala encerrada não muda de opção.
func TestJoinPolicySalaEncerrada(t *testing.T) {
	store, _, mux, token := salaComPolitica(t)
	now := time.Now().UTC()
	if err := store.UpdateRoomStatus(context.Background(), "sala-062", StatusClosed, &now); err != nil {
		t.Fatalf("falha ao encerrar sala: %v", err)
	}
	if rec := putJoinPolicy(mux, "sala-062", token, `{"student_id_required": false}`); rec.Code != http.StatusConflict {
		t.Fatalf("sala encerrada: esperado 409, obtido %d: %s", rec.Code, rec.Body.String())
	}
	if err := store.SetJoinPolicy(context.Background(), "sala-062", true); !errors.Is(err, ErrRoomClosed) {
		t.Errorf("SetJoinPolicy em sala encerrada: esperado ErrRoomClosed, obtido %v", err)
	}
	if err := store.SetJoinPolicy(context.Background(), "nao-existe", true); !errors.Is(err, ErrRoomNotFound) {
		t.Errorf("SetJoinPolicy em sala inexistente: esperado ErrRoomNotFound, obtido %v", err)
	}
}

// TestJoinSemMatricula cobre a tabela de join da spec §8 (062/RF-6203, RF-6204, RF-6208).
func TestJoinSemMatricula(t *testing.T) {
	store, handler, mux, token := salaComPolitica(t)
	conectadas := map[string]bool{}
	handler.SetStudentConnectedChecker(func(roomID, studentID string) bool {
		return conectadas[strings.ToUpper(studentID)]
	})

	// Opção desligada (padrão): vazio recusado, inclusive em chamada direta; matrícula válida entra.
	rec := joinSala(mux, "sala-062", "Convidada", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("exigida + vazio: esperado 400, obtido %d", rec.Code)
	}
	var erro map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &erro)
	if erro["error"] != errStudentIDRequired {
		t.Errorf("mensagem do 400 inesperada: %q", erro["error"])
	}
	if rec := joinSala(mux, "sala-062", "Aluno", "2025116TADS0001"); rec.Code != http.StatusOK {
		t.Fatalf("exigida + válida: esperado 200, obtido %d", rec.Code)
	}
	if rec := joinSala(mux, "sala-062", "Aluno", "2025116TADS0"); rec.Code != http.StatusBadRequest {
		t.Fatalf("exigida + formato inválido: esperado 400, obtido %d", rec.Code)
	}

	if rec := putJoinPolicy(mux, "sala-062", token, `{"student_id_required": false}`); rec.Code != http.StatusOK {
		t.Fatalf("liberar: esperado 200, obtido %d", rec.Code)
	}

	// Opção liberada: vazio entra com a claim student_id vazia.
	rec = joinSala(mux, "sala-062", "Convidada", "  ")
	if rec.Code != http.StatusOK {
		t.Fatalf("liberada + vazio: esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var resp JoinResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	claims, err := auth.ParseToken(resp.Token)
	if err != nil {
		t.Fatalf("token inválido: %v", err)
	}
	if sid, _ := claims["student_id"].(string); sid != "" {
		t.Errorf("claim student_id deveria ser vazia, obtida %q", sid)
	}
	if name, _ := claims["name"].(string); name != "Convidada" {
		t.Errorf("claim name inesperada: %q", name)
	}

	// Homônimo sem matrícula entra como outro participante.
	if rec := joinSala(mux, "sala-062", "Convidada", ""); rec.Code != http.StatusOK {
		t.Fatalf("homônimo sem matrícula: esperado 200, obtido %d", rec.Code)
	}

	// Matrícula preenchida continua normalizada e validada.
	rec = joinSala(mux, "sala-062", "Aluna", "2025116tads0002")
	if rec.Code != http.StatusOK {
		t.Fatalf("liberada + minúsculas: esperado 200, obtido %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	claims, _ = auth.ParseToken(resp.Token)
	if sid, _ := claims["student_id"].(string); sid != "2025116TADS0002" {
		t.Errorf("matrícula deveria vir em maiúsculas, obtida %q", sid)
	}
	if rec := joinSala(mux, "sala-062", "Aluna", "2025116TADS0"); rec.Code != http.StatusBadRequest {
		t.Fatalf("liberada + formato inválido: esperado 400, obtido %d", rec.Code)
	}

	// Sessão única continua para quem informa matrícula.
	conectadas["2025116TADS0002"] = true
	if rec := joinSala(mux, "sala-062", "Outra", "2025116TADS0002"); rec.Code != http.StatusConflict {
		t.Fatalf("liberada + matrícula conectada: esperado 409, obtido %d", rec.Code)
	}

	// Nome vazio continua recusado.
	if rec := joinSala(mux, "sala-062", "  ", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("liberada + nome vazio: esperado 400, obtido %d", rec.Code)
	}

	// Aluno com matrícula + 2 convidadas + aluna = 4 participantes.
	if n, _ := store.CountParticipants(context.Background(), "sala-062"); n != 4 {
		t.Errorf("esperado 4 participantes, obtido %d", n)
	}

	// Desligar de novo volta a exigir a matrícula.
	if rec := putJoinPolicy(mux, "sala-062", token, `{"student_id_required": true}`); rec.Code != http.StatusOK {
		t.Fatalf("religar: esperado 200, obtido %d", rec.Code)
	}
	if rec := joinSala(mux, "sala-062", "Convidada", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("religada + vazio: esperado 400, obtido %d", rec.Code)
	}
}
