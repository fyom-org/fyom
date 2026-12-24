package desktopui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeServerAddress(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"192.168.1.10:27402", "http://192.168.1.10:27402", false},
		{"http://host:27402/", "http://host:27402", false},
		{"https://fyom.example/prefix/", "https://fyom.example/prefix", false},
		{"ftp://host", "", true},
		{"host:27402?x=1", "", true},
		{"", "", true},
	}
	for _, c := range cases {
		got, err := NormalizeServerAddress(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("NormalizeServerAddress(%q) = %q, want error", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("NormalizeServerAddress(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}

func TestNewServerDefaultsNameToHost(t *testing.T) {
	server, err := NewServer("", "http://media.local:27402")
	if err != nil {
		t.Fatal(err)
	}
	if server.Name != "media.local:27402" {
		t.Fatalf("name = %q", server.Name)
	}
	if server.ID == "" {
		t.Fatal("expected an id")
	}
}

func TestStoresPersistLocalAsActive(t *testing.T) {
	memory := NewMemoryServerStore()
	if err := memory.SetActive(LocalServerID); err != nil {
		t.Fatalf("memory set active local: %v", err)
	}
	if memory.Active() != LocalServerID {
		t.Fatalf("memory active = %q", memory.Active())
	}

	dir := t.TempDir()
	file := NewFileServerStore(dir)
	if err := file.SetActive(LocalServerID); err != nil {
		t.Fatalf("file set active local: %v", err)
	}
	if got := NewFileServerStore(dir).Active(); got != LocalServerID {
		t.Fatalf("reopened active = %q", got)
	}
	if len(file.List()) != 0 {
		t.Fatalf("local must not enter the saved server list: %+v", file.List())
	}
}

func TestMemoryServerStoreLifecycle(t *testing.T) {
	store := NewMemoryServerStore()
	alpha, err := NewServer("Alpha", "http://alpha.local:27402")
	if err != nil {
		t.Fatal(err)
	}
	alpha, err = store.Add(alpha)
	if err != nil {
		t.Fatal(err)
	}
	// Adding the same address again reuses the entry.
	again, err := store.Add(Server{Name: "Other", URL: "http://alpha.local:27402/"})
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != alpha.ID || len(store.List()) != 1 {
		t.Fatalf("duplicate add: %+v", again)
	}
	if err := store.SetActive(alpha.ID); err != nil {
		t.Fatal(err)
	}
	if store.Active() != alpha.ID {
		t.Fatalf("active = %q", store.Active())
	}
	if err := store.Update(Server{ID: alpha.ID, Name: "Alpha 2", URL: "http://alpha.local:27402"}); err != nil {
		t.Fatal(err)
	}
	if got := store.List()[0].Name; got != "Alpha 2" {
		t.Fatalf("name = %q", got)
	}
	if err := store.SetActive(""); err != nil {
		t.Fatal(err)
	}
	if store.Active() != "" {
		t.Fatalf("active = %q", store.Active())
	}
	if err := store.Remove(alpha.ID); err != nil {
		t.Fatal(err)
	}
	if len(store.List()) != 0 {
		t.Fatalf("servers = %+v", store.List())
	}
}

func TestFileServerStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewFileServerStore(dir)
	alpha, err := NewServer("Alpha", "alpha.local:27402")
	if err != nil {
		t.Fatal(err)
	}
	alpha, err = store.Add(alpha)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetActive(alpha.ID); err != nil {
		t.Fatal(err)
	}

	reopened := NewFileServerStore(dir)
	servers := reopened.List()
	if len(servers) != 1 || servers[0].Name != "Alpha" || servers[0].URL != "http://alpha.local:27402" {
		t.Fatalf("servers = %+v", servers)
	}
	if reopened.Active() != alpha.ID {
		t.Fatalf("active = %q", reopened.Active())
	}
	info, err := os.Stat(filepath.Join(dir, "servers.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}

	if err := reopened.Remove(alpha.ID); err != nil {
		t.Fatal(err)
	}
	if reopened.Active() != "" || len(reopened.List()) != 0 {
		t.Fatalf("after remove: %+v active=%q", reopened.List(), reopened.Active())
	}
	data, _ := os.ReadFile(filepath.Join(dir, "servers.json"))
	var file serverFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("read back: %v", err)
	}
}

func TestMemoryTokenStoreKeyedByServer(t *testing.T) {
	store := &MemoryTokenStore{}
	store.Set("a", "tok-a")
	store.Set("b", "tok-b")
	if store.Get("a") != "tok-a" || store.Get("b") != "tok-b" {
		t.Fatalf("tokens = %q %q", store.Get("a"), store.Get("b"))
	}
	store.Clear("a")
	if store.Get("a") != "" || store.Get("b") != "tok-b" {
		t.Fatalf("after clear: %q %q", store.Get("a"), store.Get("b"))
	}
}

func TestSelfSignedTLSCarriedOnlyForHTTPS(t *testing.T) {
	secure, err := NewServerWithOptions("Secure", "https://media.local:27402", true)
	if err != nil {
		t.Fatal(err)
	}
	if !secure.SelfSignedTLS {
		t.Fatal("https server lost its self-signed choice")
	}
	plain, err := NewServerWithOptions("Plain", "http://media.local:27402", true)
	if err != nil {
		t.Fatal(err)
	}
	if plain.SelfSignedTLS {
		t.Fatal("http server kept a self-signed choice")
	}

	dir := t.TempDir()
	store := NewFileServerStore(dir)
	added, err := store.Add(secure)
	if err != nil {
		t.Fatal(err)
	}
	reopened := NewFileServerStore(dir)
	servers := reopened.List()
	if len(servers) != 1 || !servers[0].SelfSignedTLS {
		t.Fatalf("servers after reopen = %+v", servers)
	}
	if err := reopened.Update(Server{ID: added.ID, URL: "http://media.local:27402", SelfSignedTLS: true}); err != nil {
		t.Fatal(err)
	}
	if got := reopened.List()[0].SelfSignedTLS; got {
		t.Fatal("update to http kept the self-signed choice")
	}
}
