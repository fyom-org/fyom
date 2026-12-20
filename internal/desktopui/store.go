package desktopui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

// TokenStore persists session JWTs between launches, keyed by the id
// of the server they belong to (LocalServerID for the in-process
// desktop runtime).
type TokenStore interface {
	Get(serverID string) string
	Set(serverID, token string)
	Clear(serverID string)
}

// MemoryTokenStore keeps tokens in process memory (tests, fallback).
type MemoryTokenStore struct {
	mu     sync.Mutex
	tokens map[string]string
}

// Get returns the in-memory token for a server.
func (s *MemoryTokenStore) Get(serverID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokens[serverID]
}

// Set replaces the in-memory token for a server.
func (s *MemoryTokenStore) Set(serverID, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tokens == nil {
		s.tokens = make(map[string]string)
	}
	if token == "" {
		delete(s.tokens, serverID)
		return
	}
	s.tokens[serverID] = token
}

// Clear empties the in-memory token for a server.
func (s *MemoryTokenStore) Clear(serverID string) { s.Set(serverID, "") }

// secretBackend is the OS credential store; mygo.Secrets in production.
// Android keeps its secrets encrypted with an Android Keystore key, iOS
// in the Keychain.
type secretBackend interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
}

type mygoSecrets struct{}

func (mygoSecrets) Get(key string) ([]byte, error)     { return mygo.Secrets.Get(key) }
func (mygoSecrets) Set(key string, value []byte) error { return mygo.Secrets.Set(key, value) }
func (mygoSecrets) Delete(key string) error            { return mygo.Secrets.Delete(key) }

// SecretsTokenStore keeps tokens in the OS credential store via
// mygo.Secrets. Desktops may fall back to a 0600 file where no
// credential store is available (e.g. Linux without a Secret Service);
// phones never do, and migrate the plaintext files older builds wrote.
type SecretsTokenStore struct {
	dir       string
	allowFile bool
	backend   secretBackend

	mu          sync.Mutex
	migrateOnce sync.Once
}

// NewSecretsTokenStore returns the default desktop token store.
func NewSecretsTokenStore() *SecretsTokenStore {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = ""
	} else {
		dir = filepath.Join(dir, "fyom")
	}
	return newSecretsTokenStore(dir, true)
}

// NewSecretsTokenStoreIn keeps tokens in the credential store in dir,
// the app's own data directory (servers.json lives there too). Phones
// set allowFile false: they never write tokens in the clear, and move
// legacy files into the Keystore or Keychain.
func NewSecretsTokenStoreIn(dir string) *SecretsTokenStore {
	return newSecretsTokenStore(dir, plaintextTokenFiles)
}

func newSecretsTokenStore(dir string, allowFile bool) *SecretsTokenStore {
	return &SecretsTokenStore{dir: dir, allowFile: allowFile, backend: mygoSecrets{}}
}

// ensureMigrated moves tokens written by older phone builds into the
// credential store, then removes the files.
func (s *SecretsTokenStore) ensureMigrated() {
	if s.allowFile {
		return
	}
	s.migrateOnce.Do(s.migrateLegacyFiles)
}

func (s *SecretsTokenStore) migrateLegacyFiles() {
	if s.dir == "" {
		return
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, "native-token") {
			continue
		}
		path := filepath.Join(s.dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		token := strings.TrimSpace(string(data))
		serverID := strings.TrimPrefix(strings.TrimPrefix(name, "native-token"), "-")
		if token == "" {
			_ = os.Remove(path)
			continue
		}
		if err := s.backend.Set(secretName(serverID), []byte(token)); err == nil {
			_ = os.Remove(path)
		}
	}
}

// secretName is the credential-store key of a server's token. The
// in-process desktop server keeps the historical name.
func secretName(serverID string) string {
	if serverID == "" || serverID == LocalServerID {
		return "session-token"
	}
	return "session-token:" + serverID
}

// fallbackPath is the 0600 file used when no credential store exists.
func (s *SecretsTokenStore) fallbackPath(serverID string) string {
	if s.dir == "" {
		return ""
	}
	name := "native-token"
	if serverID != "" && serverID != LocalServerID {
		// Server ids are hex; keep the name safe regardless.
		name += "-" + strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
				return r
			}
			return '-'
		}, serverID)
	}
	return filepath.Join(s.dir, name)
}

// Get returns the stored token from the OS credential store; desktops
// may fall back to the on-disk file when no credential store exists.
func (s *SecretsTokenStore) Get(serverID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureMigrated()
	if data, err := s.backend.Get(secretName(serverID)); err == nil && len(data) > 0 {
		return string(data)
	}
	if !s.allowFile {
		return ""
	}
	if path := s.fallbackPath(serverID); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

// Set stores the token in the OS credential store; desktops may fall
// back to a 0600 file, phones drop it rather than write it in the clear.
func (s *SecretsTokenStore) Set(serverID, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token == "" {
		s.clearLocked(serverID)
		return
	}
	s.ensureMigrated()
	if err := s.backend.Set(secretName(serverID), []byte(token)); err == nil {
		// A token stored before the switch to the credential store is
		// no longer needed.
		s.removeFallback(serverID)
		return
	}
	if !s.allowFile {
		return
	}
	path := s.fallbackPath(serverID)
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
		_ = os.WriteFile(path, []byte(token), 0o600)
	}
}

// Clear deletes the stored token from both backends.
func (s *SecretsTokenStore) Clear(serverID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearLocked(serverID)
}

func (s *SecretsTokenStore) clearLocked(serverID string) {
	s.ensureMigrated()
	_ = s.backend.Delete(secretName(serverID))
	s.removeFallback(serverID)
}

func (s *SecretsTokenStore) removeFallback(serverID string) {
	if path := s.fallbackPath(serverID); path != "" {
		_ = os.Remove(path)
	}
}
