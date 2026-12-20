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

// SecretsTokenStore keeps tokens in the OS credential store via
// mygo.Secrets, falling back to a 0600 file when no credential store
// is available (e.g. Linux without a Secret Service).
type SecretsTokenStore struct {
	dir string
	mu  sync.Mutex
}

// NewSecretsTokenStore returns the default desktop token store.
func NewSecretsTokenStore() *SecretsTokenStore {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = ""
	}
	return &SecretsTokenStore{dir: dir}
}

// NewSecretsTokenStoreIn keeps the file fallback under dir, which is
// what phones use: they have no user config directory of their own.
func NewSecretsTokenStoreIn(dir string) *SecretsTokenStore {
	return &SecretsTokenStore{dir: dir}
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
	return filepath.Join(s.dir, "fyom", name)
}

// Get returns the stored token from the OS credential store, falling
// back to the on-disk file when no credential store is available.
func (s *SecretsTokenStore) Get(serverID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if data, err := mygo.Secrets.Get(secretName(serverID)); err == nil && len(data) > 0 {
		return string(data)
	}
	if path := s.fallbackPath(serverID); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

// Set stores the token in the OS credential store, falling back to a
// 0600 file when unavailable.
func (s *SecretsTokenStore) Set(serverID, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token == "" {
		s.clearLocked(serverID)
		return
	}
	if err := mygo.Secrets.Set(secretName(serverID), []byte(token)); err == nil {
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
	_ = mygo.Secrets.Delete(secretName(serverID))
	if path := s.fallbackPath(serverID); path != "" {
		_ = os.Remove(path)
	}
}
