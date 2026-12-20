package desktopui

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// fakeSecretBackend stands in for mygo.Secrets (the OS credential store).
type fakeSecretBackend struct {
	mu     sync.Mutex
	values map[string]string
	err    error
}

func (f *fakeSecretBackend) Get(key string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return []byte(f.values[key]), nil
}

func (f *fakeSecretBackend) Set(key string, value []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	if f.values == nil {
		f.values = make(map[string]string)
	}
	f.values[key] = string(value)
	return nil
}

func (f *fakeSecretBackend) Delete(key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	delete(f.values, key)
	return nil
}

func (f *fakeSecretBackend) value(key string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.values[key]
}

// legacyFile writes a plaintext token where older phone builds kept it.
func legacyFile(t *testing.T, dir, serverID, token string) string {
	t.Helper()
	name := "native-token"
	if serverID != "" && serverID != LocalServerID {
		name += "-" + serverID
	}
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(token), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSecretsTokenStoreMigratesLegacyPhoneFiles(t *testing.T) {
	dir := t.TempDir()
	path := legacyFile(t, dir, "srv-a", "token-a")
	empty := legacyFile(t, dir, "srv-b", "  \n")
	backend := &fakeSecretBackend{}

	store := newSecretsTokenStore(dir, false)
	store.backend = backend
	if got := store.Get("srv-a"); got != "token-a" {
		t.Fatalf("token = %q, want token-a", got)
	}
	if got := backend.value(secretName("srv-a")); got != "token-a" {
		t.Fatalf("credential store = %q, want token-a", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("legacy file still exists: %v", err)
	}
	if _, err := os.Stat(empty); !os.IsNotExist(err) {
		t.Errorf("empty legacy file still exists: %v", err)
	}
}

func TestSecretsTokenStoreNeverWritesPhoneTokenFile(t *testing.T) {
	dir := t.TempDir()
	backend := &fakeSecretBackend{err: os.ErrPermission}

	store := newSecretsTokenStore(dir, false)
	store.backend = backend
	store.Set("srv-a", "token-a")
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read store dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("phone store created %v, want no token files", entries)
	}
	if got := store.Get("srv-a"); got != "" {
		t.Fatalf("token = %q, want empty when the credential store fails", got)
	}
}

func TestSecretsTokenStoreDesktopFallback(t *testing.T) {
	dir := t.TempDir()
	store := newSecretsTokenStore(dir, true)
	store.backend = &fakeSecretBackend{err: os.ErrPermission}

	store.Set("srv-a", "token-a")
	path := store.fallbackPath("srv-a")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("fallback file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("fallback mode = %o, want 600", perm)
	}
	if got := store.Get("srv-a"); got != "token-a" {
		t.Fatalf("token = %q, want token-a", got)
	}
}

func TestSecretsTokenStoreUsesCredentialStore(t *testing.T) {
	dir := t.TempDir()
	legacy := legacyFile(t, dir, "srv-a", "old-token")
	backend := &fakeSecretBackend{}

	store := newSecretsTokenStore(dir, false)
	store.backend = backend
	store.Set("srv-a", "token-a")
	if got := backend.value(secretName("srv-a")); got != "token-a" {
		t.Fatalf("credential store = %q, want token-a", got)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Errorf("legacy file still exists: %v", err)
	}
	store.Clear("srv-a")
	if got := backend.value(secretName("srv-a")); got != "" {
		t.Fatalf("credential store = %q after Clear, want empty", got)
	}
}
