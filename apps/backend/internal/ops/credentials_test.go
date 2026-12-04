package ops

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) (*CredentialStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dados", "ops.json")
	return NewCredentialStore(path), path
}

func TestCredentialStore_SemArquivo(t *testing.T) {
	s, _ := newTestStore(t)
	if err := s.Load(); !errors.Is(err, ErrNoCredential) {
		t.Fatalf("Load sem arquivo = %v, want ErrNoCredential", err)
	}
	if s.Configured() || s.PanelPath() != "" || s.Generation() != 0 {
		t.Fatal("store sem arquivo não deveria ter credencial")
	}
	if s.VerifyLogin("x", "y") || s.VerifyPIN("1234") {
		t.Fatal("verificação sem credencial deveria falhar")
	}
}

func TestCredentialStore_SalvaECarrega(t *testing.T) {
	s, path := newTestStore(t)
	panel, err := s.Save("  Operador Chefe ", "senha-muito-forte", "4821")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !validPanelPath(panel) || len(panel) != 22 {
		t.Fatalf("caminho do painel inválido: %q", panel)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, plain := range []string{"Operador", "operador chefe", "senha-muito-forte", "4821"} {
		if strings.Contains(string(data), plain) {
			t.Fatalf("arquivo contém texto claro %q", plain)
		}
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("permissão = %v, want 0600", info.Mode().Perm())
		}
	}

	other := NewCredentialStore(path)
	if err := other.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if other.PanelPath() != panel || other.Generation() != 1 {
		t.Fatalf("carregado: caminho %q geração %d", other.PanelPath(), other.Generation())
	}
	if !other.VerifyLogin("operador chefe", "senha-muito-forte") {
		t.Fatal("login certo (nome sem diferenciar maiúsculas e espaços) deveria passar")
	}
	if other.VerifyLogin("operador chefe", "senha-errada-xx") || other.VerifyLogin("outro", "senha-muito-forte") {
		t.Fatal("login errado deveria falhar")
	}
	if !other.VerifyPIN("4821") || other.VerifyPIN("4822") || other.VerifyPIN("") {
		t.Fatal("verificação de PIN incorreta")
	}
}

func TestCredentialStore_RecadastroTrocaCaminhoEGeracao(t *testing.T) {
	s, _ := newTestStore(t)
	p1, err := s.Save("operador", "senha-muito-forte", "1111")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.Save("novo", "outra-senha-forte", "2222")
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 {
		t.Fatal("recadastro deveria gerar outro caminho")
	}
	if s.Generation() != 2 {
		t.Fatalf("geração = %d, want 2", s.Generation())
	}
	if s.VerifyLogin("operador", "senha-muito-forte") || !s.VerifyLogin("novo", "outra-senha-forte") {
		t.Fatal("a credencial antiga deveria deixar de valer")
	}
}

func TestCredentialStore_ArquivoInvalido(t *testing.T) {
	cases := map[string]string{
		"json quebrado":  "{",
		"versao errada":  `{"version":9,"generation":1}`,
		"hash invalido":  `{"version":1,"generation":1,"name_hash":"x","password_hash":"x","pin_hash":"x","panel_path":"AAAAAAAAAAAAAAAAAAAAAA"}`,
		"caminho curto":  "",
		"geracao zerada": "",
	}
	s, path := newTestStore(t)
	if _, err := s.Save("operador", "senha-muito-forte", "1234"); err != nil {
		t.Fatal(err)
	}
	valid, _ := os.ReadFile(path)
	var f credentialFile
	_ = json.Unmarshal(valid, &f)
	short := f
	short.PanelPath = "abc"
	b, _ := json.Marshal(short)
	cases["caminho curto"] = string(b)
	zero := f
	zero.Generation = 0
	b, _ = json.Marshal(zero)
	cases["geracao zerada"] = string(b)

	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			st := NewCredentialStore(path)
			err := st.Load()
			if !errors.Is(err, ErrCorruptCredential) {
				t.Fatalf("Load = %v, want ErrCorruptCredential", err)
			}
			if strings.Contains(err.Error(), content) && content != "" {
				t.Fatal("o erro não pode conter o conteúdo do arquivo")
			}
			if st.Configured() || st.VerifyPIN("1234") {
				t.Fatal("arquivo inválido não pode habilitar o painel")
			}
		})
	}
}

func TestValidateSetup(t *testing.T) {
	cases := []struct {
		name, password, pin, field string
	}{
		{"operador", "senha-muito-forte", "1234", ""},
		{" ab ", "senha-muito-forte", "1234", "name"},
		{strings.Repeat("a", 65), "senha-muito-forte", "1234", "name"},
		{"operador", "curta", "1234", "password"},
		{"operador", strings.Repeat("s", 129), "1234", "password"},
		{"operador", "senha-muito-forte", "123", "pin"},
		{"operador", "senha-muito-forte", "12a4", "pin"},
		{"operador", "senha-muito-forte", "12345", "pin"},
	}
	for _, c := range cases {
		err := ValidateSetup(c.name, c.password, c.pin)
		got := ""
		if err != nil {
			got = err.Field
		}
		if got != c.field {
			t.Errorf("ValidateSetup(%q,%q,%q) campo = %q, want %q", c.name, c.password, c.pin, got, c.field)
		}
	}
}

func TestDecodeHash_ParametrosForaDoLimite(t *testing.T) {
	for _, h := range []string{
		"argon2id$v=19$m=999999999,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"argon2id$v=19$m=65536,t=99,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"argon2i$v=19$m=65536,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	} {
		if _, _, err := decodeHash(h); err == nil {
			t.Errorf("decodeHash(%q) deveria falhar", h)
		}
	}
}

// BenchmarkVerifySecret mede uma verificação (RNF-5804: 50–300 ms na máquina do professor).
func BenchmarkVerifySecret(b *testing.B) {
	h, err := hashSecret("senha-muito-forte")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		verifySecret(h, "senha-muito-forte")
	}
}
