package desktopui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// LocalServerID is the id of the in-process desktop runtime. It never
// appears in the server list, but desktop shells persist it as the
// active choice so "this device" is restored on the next launch.
const LocalServerID = "local"

// Server is a saved fyom server the app can connect to.
type Server struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	URL  string `json:"url"`
	// SelfSignedTLS skips certificate verification for this server, for
	// a server behind a self-signed certificate. Ignored for http.
	SelfSignedTLS bool `json:"self_signed_tls,omitempty"`
}

// DisplayName is the label to show for the server.
func (s Server) DisplayName() string {
	if strings.TrimSpace(s.Name) != "" {
		return s.Name
	}
	if u, err := url.Parse(s.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return s.URL
}

// ServerStore persists the server list and the active server between
// launches. Implementations normalize URLs through NewServer/Edit.
type ServerStore interface {
	List() []Server
	Active() string
	Add(s Server) (Server, error)
	Update(s Server) error
	Remove(id string) error
	SetActive(id string) error
}

// NewServer validates a user-entered address and builds a server with a
// fresh id. An empty name defaults to the host.
func NewServer(name, rawURL string) (Server, error) {
	return NewServerWithOptions(name, rawURL, false)
}

// NewServerWithOptions is NewServer with the self-signed TLS choice.
func NewServerWithOptions(name, rawURL string, selfSigned bool) (Server, error) {
	normalized, host, err := normalizeServerURL(rawURL)
	if err != nil {
		return Server{}, err
	}
	if strings.TrimSpace(name) == "" {
		name = host
	}
	id, err := newServerID()
	if err != nil {
		return Server{}, err
	}
	return Server{
		ID:            id,
		Name:          strings.TrimSpace(name),
		URL:           normalized,
		SelfSignedTLS: selfSignedForURL(normalized, selfSigned),
	}, nil
}

// selfSignedForURL keeps the choice only for an https address.
func selfSignedForURL(normalized string, want bool) bool {
	return want && strings.HasPrefix(normalized, "https://")
}

// NormalizeServerAddress returns the canonical address of a server URL,
// adding http:// when no scheme is given and trimming a trailing slash.
func NormalizeServerAddress(rawURL string) (string, error) {
	normalized, _, err := normalizeServerURL(rawURL)
	return normalized, err
}

func normalizeServerURL(rawURL string) (normalized, host string, err error) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return "", "", fmt.Errorf("server address is required")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("invalid server address")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", "", fmt.Errorf("server address must be http or https")
	}
	if u.Host == "" {
		return "", "", fmt.Errorf("server address needs a host")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", "", fmt.Errorf("server address cannot carry credentials, a query or a fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String(), u.Host, nil
}

func newServerID() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// findServerByURL returns the index of the server with this URL, or -1.
func findServerByURL(servers []Server, rawURL string) int {
	normalized, _, err := normalizeServerURL(rawURL)
	if err != nil {
		return -1
	}
	for i, s := range servers {
		if s.URL == normalized {
			return i
		}
	}
	return -1
}

// MemoryServerStore keeps the server list in process memory (tests).
type MemoryServerStore struct {
	mu      sync.Mutex
	servers []Server
	active  string
}

// NewMemoryServerStore returns an empty in-memory store.
func NewMemoryServerStore() *MemoryServerStore { return &MemoryServerStore{} }

// List returns the saved servers in order.
func (s *MemoryServerStore) List() []Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Server(nil), s.servers...)
}

// Active returns the active server id ("" when none).
func (s *MemoryServerStore) Active() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

// Add saves a server, reusing the existing entry for the same address.
func (s *MemoryServerStore) Add(server Server) (Server, error) {
	normalized, host, err := normalizeServerURL(server.URL)
	if err != nil {
		return Server{}, err
	}
	server.URL = normalized
	server.SelfSignedTLS = selfSignedForURL(normalized, server.SelfSignedTLS)
	if strings.TrimSpace(server.Name) == "" {
		server.Name = host
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := findServerByURL(s.servers, normalized); i >= 0 {
		return s.servers[i], nil
	}
	if server.ID == "" {
		id, err := newServerID()
		if err != nil {
			return Server{}, err
		}
		server.ID = id
	}
	s.servers = append(s.servers, server)
	return server, nil
}

// Update replaces a server's name and address.
func (s *MemoryServerStore) Update(server Server) error {
	normalized, host, err := normalizeServerURL(server.URL)
	if err != nil {
		return err
	}
	server.URL = normalized
	server.SelfSignedTLS = selfSignedForURL(normalized, server.SelfSignedTLS)
	if strings.TrimSpace(server.Name) == "" {
		server.Name = host
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index := -1
	for i := range s.servers {
		if s.servers[i].ID == server.ID {
			index = i
			continue
		}
		if s.servers[i].URL == normalized {
			return fmt.Errorf("another server already uses this address")
		}
	}
	if index < 0 {
		return fmt.Errorf("server not found")
	}
	s.servers[index] = server
	return nil
}

// Remove deletes a server and clears the active id when it pointed there.
func (s *MemoryServerStore) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.servers[:0]
	found := false
	for _, server := range s.servers {
		if server.ID == id {
			found = true
			continue
		}
		out = append(out, server)
	}
	if !found {
		return fmt.Errorf("server not found")
	}
	s.servers = out
	if s.active == id {
		s.active = ""
	}
	return nil
}

// SetActive records the active server id.
func (s *MemoryServerStore) SetActive(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.knownActive(id) {
		return fmt.Errorf("server not found")
	}
	s.active = id
	return nil
}

func (s *MemoryServerStore) knownActive(id string) bool {
	if id == "" || id == LocalServerID {
		return true
	}
	for _, server := range s.servers {
		if server.ID == id {
			return true
		}
	}
	return false
}

// FileServerStore persists the server list as JSON in a directory.
type FileServerStore struct {
	path string
	mu   sync.Mutex
}

type serverFile struct {
	Active  string   `json:"active,omitempty"`
	Servers []Server `json:"servers"`
}

// NewFileServerStore stores servers.json under dir (created on save).
func NewFileServerStore(dir string) *FileServerStore {
	return &FileServerStore{path: filepath.Join(dir, "servers.json")}
}

func (s *FileServerStore) load() serverFile {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return serverFile{}
	}
	var file serverFile
	if err := json.Unmarshal(data, &file); err != nil {
		return serverFile{}
	}
	return file
}

func (s *FileServerStore) save(file serverFile) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// List returns the saved servers in order.
func (s *FileServerStore) List() []Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Server(nil), s.load().Servers...)
}

// Active returns the active server id.
func (s *FileServerStore) Active() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load().Active
}

// Add saves a server, reusing the existing entry for the same address.
func (s *FileServerStore) Add(server Server) (Server, error) {
	normalized, host, err := normalizeServerURL(server.URL)
	if err != nil {
		return Server{}, err
	}
	server.URL = normalized
	server.SelfSignedTLS = selfSignedForURL(normalized, server.SelfSignedTLS)
	if strings.TrimSpace(server.Name) == "" {
		server.Name = host
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	file := s.load()
	if i := findServerByURL(file.Servers, normalized); i >= 0 {
		return file.Servers[i], nil
	}
	if server.ID == "" {
		id, err := newServerID()
		if err != nil {
			return Server{}, err
		}
		server.ID = id
	}
	file.Servers = append(file.Servers, server)
	if err := s.save(file); err != nil {
		return Server{}, err
	}
	return server, nil
}

// Update replaces a server's name and address.
func (s *FileServerStore) Update(server Server) error {
	normalized, host, err := normalizeServerURL(server.URL)
	if err != nil {
		return err
	}
	server.URL = normalized
	server.SelfSignedTLS = selfSignedForURL(normalized, server.SelfSignedTLS)
	if strings.TrimSpace(server.Name) == "" {
		server.Name = host
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	file := s.load()
	index := -1
	for i := range file.Servers {
		if file.Servers[i].ID == server.ID {
			index = i
			continue
		}
		if file.Servers[i].URL == normalized {
			return fmt.Errorf("another server already uses this address")
		}
	}
	if index < 0 {
		return fmt.Errorf("server not found")
	}
	file.Servers[index] = server
	return s.save(file)
}

// Remove deletes a server and clears the active id when it pointed there.
func (s *FileServerStore) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	file := s.load()
	out := file.Servers[:0]
	found := false
	for _, server := range file.Servers {
		if server.ID == id {
			found = true
			continue
		}
		out = append(out, server)
	}
	if !found {
		return fmt.Errorf("server not found")
	}
	file.Servers = out
	if file.Active == id {
		file.Active = ""
	}
	return s.save(file)
}

// SetActive records the active server id.
func (s *FileServerStore) SetActive(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	file := s.load()
	if id != "" && id != LocalServerID {
		found := false
		for _, server := range file.Servers {
			if server.ID == id {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("server not found")
		}
	}
	file.Active = id
	return s.save(file)
}
