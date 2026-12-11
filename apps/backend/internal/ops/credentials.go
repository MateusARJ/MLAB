// Package ops implementa o painel de diagnóstico (feature 058, ADR 0013): credencial própria em arquivo local,
// entrada em dois passos, visão das salas e moderação.
package ops

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Parâmetros do argon2id (RNF-5804). Ficam gravados em cada hash, então mudá-los não invalida hashes antigos.
const (
	argonTime    = 2
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 1
	argonKeyLen  = 32
	argonSaltLen = 16

	// panelPathBytes gera um caminho de 22 caracteres base64url (128 bits — RF-5804).
	panelPathBytes = 16

	credentialFileVersion = 1
)

var (
	// ErrNoCredential indica que o arquivo de credencial ainda não existe (nenhum cadastro feito).
	ErrNoCredential = errors.New("ops: credencial não cadastrada")
	// ErrCorruptCredential indica arquivo ilegível ou com formato inválido. O conteúdo nunca vai para o erro.
	ErrCorruptCredential = errors.New("ops: arquivo de credencial inválido")

	pinRe = regexp.MustCompile(`^[0-9]{4}$`)
)

// credentialFile é o conteúdo do arquivo (RF-5801): só hashes e o caminho do painel, nenhum texto claro.
type credentialFile struct {
	Version      int    `json:"version"`
	Generation   int    `json:"generation"`
	NameHash     string `json:"name_hash"`
	PasswordHash string `json:"password_hash"`
	PINHash      string `json:"pin_hash"`
	PanelPath    string `json:"panel_path"`
}

// CredentialStore lê e grava a credencial do painel no arquivo indicado por MLAB_OPS_FILE.
type CredentialStore struct {
	path string

	mu  sync.RWMutex
	cur *credentialFile
}

// NewCredentialStore cria o store do arquivo informado. Não lê o arquivo: chame Load.
func NewCredentialStore(path string) *CredentialStore {
	return &CredentialStore{path: path}
}

// Load lê o arquivo. Arquivo ausente devolve ErrNoCredential; ilegível ou inválido, ErrCorruptCredential. Nos dois
// casos o store fica sem credencial e o painel não existe (spec §9).
func (s *CredentialStore) Load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		s.set(nil)
		if errors.Is(err, os.ErrNotExist) {
			return ErrNoCredential
		}
		return ErrCorruptCredential
	}
	var f credentialFile
	if err := json.Unmarshal(data, &f); err != nil || !f.valid() {
		s.set(nil)
		return ErrCorruptCredential
	}
	s.set(&f)
	return nil
}

func (f *credentialFile) valid() bool {
	if f.Version != credentialFileVersion || f.Generation < 1 || !validPanelPath(f.PanelPath) {
		return false
	}
	for _, h := range []string{f.NameHash, f.PasswordHash, f.PINHash} {
		if _, _, err := decodeHash(h); err != nil {
			return false
		}
	}
	return true
}

func (s *CredentialStore) set(f *credentialFile) {
	s.mu.Lock()
	s.cur = f
	s.mu.Unlock()
}

func (s *CredentialStore) get() *credentialFile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur
}

// Configured informa se há credencial cadastrada e válida.
func (s *CredentialStore) Configured() bool { return s.get() != nil }

// PanelPath devolve o segmento do caminho do painel (sem barras), ou "" sem credencial.
func (s *CredentialStore) PanelPath() string {
	if f := s.get(); f != nil {
		return f.PanelPath
	}
	return ""
}

// Generation devolve a geração da credencial (incrementada a cada cadastro), ou 0 sem credencial. Vai na claim `sid`
// do JWT do painel para invalidar sessões antigas no recadastro (RF-5804).
func (s *CredentialStore) Generation() int {
	if f := s.get(); f != nil {
		return f.Generation
	}
	return 0
}

// Save grava uma credencial nova e um caminho de painel novo, com a geração seguinte, e devolve o caminho. A gravação
// é atômica (arquivo temporário + rename) e o arquivo fica com permissão 0600 onde o sistema suportar (RNF-5802).
// Não valida os campos: use ValidateSetup antes.
func (s *CredentialStore) Save(name, password, pin string) (string, error) {
	panelPath, err := randomToken(panelPathBytes)
	if err != nil {
		return "", err
	}
	f := &credentialFile{
		Version:    credentialFileVersion,
		Generation: s.Generation() + 1,
		PanelPath:  panelPath,
	}
	if f.NameHash, err = hashSecret(normalizeName(name)); err != nil {
		return "", err
	}
	if f.PasswordHash, err = hashSecret(password); err != nil {
		return "", err
	}
	if f.PINHash, err = hashSecret(pin); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return "", err
	}
	if err := writeFileAtomic(s.path, data); err != nil {
		return "", err
	}
	s.set(f)
	return panelPath, nil
}

// VerifyLogin confere nome e senha. Os dois hashes são sempre calculados, para o tempo não indicar qual dos dois
// errou (RF-5808).
func (s *CredentialStore) VerifyLogin(name, password string) bool {
	f := s.get()
	if f == nil {
		return false
	}
	nameOK := verifySecret(f.NameHash, normalizeName(name))
	passOK := verifySecret(f.PasswordHash, password)
	return nameOK && passOK
}

// VerifyPIN confere o PIN.
func (s *CredentialStore) VerifyPIN(pin string) bool {
	f := s.get()
	if f == nil {
		return false
	}
	return verifySecret(f.PINHash, pin)
}

// FieldError é um erro de validação do cadastro, com o campo que o causou (contracts/ops-api.md).
type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string { return e.Message }

// ValidateSetup valida os campos do cadastro (RF-5804): nome de 3 a 64 caracteres após trim, senha de 10 a 128 e
// PIN de exatamente 4 dígitos.
func ValidateSetup(name, password, pin string) *FieldError {
	if n := utf8.RuneCountInString(strings.TrimSpace(name)); n < 3 || n > 64 {
		return &FieldError{Field: "name", Message: "O nome deve ter de 3 a 64 caracteres."}
	}
	if n := utf8.RuneCountInString(password); n < 10 || n > 128 {
		return &FieldError{Field: "password", Message: "A senha deve ter de 10 a 128 caracteres."}
	}
	if !pinRe.MatchString(pin) {
		return &FieldError{Field: "pin", Message: "O PIN deve ter exatamente 4 dígitos."}
	}
	return nil
}

// normalizeName ignora espaços nas pontas e maiúsculas no nome de acesso.
func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// ── hash ──────────────────────────────────────────────────────────────────────

var b64 = base64.RawStdEncoding

// hashSecret devolve "argon2id$v=19$m=<KiB>,t=<n>,p=<n>$<sal>$<hash>".
func hashSecret(secret string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(secret), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

type argonParams struct {
	memory  uint32
	time    uint32
	threads uint8
}

func decodeHash(encoded string) (argonParams, [2][]byte, error) {
	var p argonParams
	var out [2][]byte
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != "argon2id" {
		return p, out, ErrCorruptCredential
	}
	var version int
	if _, err := fmt.Sscanf(parts[1], "v=%d", &version); err != nil || version != argon2.Version {
		return p, out, ErrCorruptCredential
	}
	var threads uint32
	if _, err := fmt.Sscanf(parts[2], "m=%d,t=%d,p=%d", &p.memory, &p.time, &threads); err != nil ||
		p.memory < 8 || p.memory > 1<<21 || p.time < 1 || p.time > 16 || threads < 1 || threads > 16 {
		return p, out, ErrCorruptCredential
	}
	p.threads = uint8(threads)
	salt, err := b64.DecodeString(parts[3])
	if err != nil || len(salt) < 8 {
		return p, out, ErrCorruptCredential
	}
	key, err := b64.DecodeString(parts[4])
	if err != nil || len(key) < 16 {
		return p, out, ErrCorruptCredential
	}
	out[0], out[1] = salt, key
	return p, out, nil
}

func verifySecret(encoded, secret string) bool {
	p, sk, err := decodeHash(encoded)
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(secret), sk[0], p.time, p.memory, p.threads, uint32(len(sk[1])))
	return subtle.ConstantTimeCompare(got, sk[1]) == 1
}

// ── utilitários ───────────────────────────────────────────────────────────────

// randomToken devolve n bytes aleatórios em base64url sem padding.
func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

var panelPathRe = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

func validPanelPath(p string) bool { return panelPathRe.MatchString(p) }

// writeFileAtomic grava em um temporário na mesma pasta e troca pelo destino.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ops-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // sem efeito depois do rename
	// os.CreateTemp já cria com 0600 no Unix; no Windows o arquivo herda as permissões da pasta do usuário.
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
