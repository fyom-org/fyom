package desktopui

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/discovery"
)

// lanServerAPI is a per-server fake: the session token maps to a user,
// and the status endpoint can be made unreachable.
type lanServerAPI struct {
	*fakeAPI
	name string

	mu        sync.Mutex
	users     map[string]*client.User
	statusErr error
}

func newLANServerAPI(name string) *lanServerAPI {
	return &lanServerAPI{fakeAPI: &fakeAPI{}, name: name, users: make(map[string]*client.User)}
}

func (s *lanServerAPI) SystemStatus(ctx context.Context) (*client.SystemStatus, error) {
	s.mu.Lock()
	err := s.statusErr
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.fakeAPI.SystemStatus(ctx)
}

func (s *lanServerAPI) setStatusErr(err error) {
	s.mu.Lock()
	s.statusErr = err
	s.mu.Unlock()
}

func (s *lanServerAPI) Me(context.Context) (*client.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if user := s.users[s.token]; user != nil {
		return user, nil
	}
	return nil, &client.APIError{Status: 401, Code: "unauthorized"}
}

func (s *lanServerAPI) Login(_ context.Context, username, password string) (*client.LoginData, error) {
	var role, id string
	switch {
	case username == "alice" && password == "secret":
		role, id = "user", "u1"
	case username == "admin" && password == "secret1":
		role, id = "admin", "u0"
	default:
		return nil, &client.APIError{Status: 401, Code: "invalid_credentials"}
	}
	token := "tok-" + s.name + "-" + id
	user := &client.User{ID: id, Username: username, Role: role}
	s.mu.Lock()
	s.users[token] = user
	s.mu.Unlock()
	s.token = token
	return &client.LoginData{AccessToken: token, TokenType: "Bearer", User: user}, nil
}

type lanFixture struct {
	lan    *LAN
	store  *MemoryServerStore
	tokens *MemoryTokenStore
	apis   map[string]*lanServerAPI
	apiFor func(Server) *lanServerAPI
	browse func(context.Context, func([]discovery.Candidate)) error
}

func newLANFixture(t *testing.T) *lanFixture {
	t.Helper()
	f := &lanFixture{
		store:  NewMemoryServerStore(),
		tokens: &MemoryTokenStore{},
		apis:   make(map[string]*lanServerAPI),
	}
	apiFor := func(server Server) *lanServerAPI {
		if api := f.apis[server.ID]; api != nil {
			return api
		}
		api := newLANServerAPI(server.DisplayName())
		f.apis[server.ID] = api
		return api
	}
	f.lan = NewLAN(LANOptions{
		Servers: f.store,
		Tokens:  f.tokens,
		NewApp: func(server Server) *App {
			return newLANApp(apiFor(server), f.tokens, server, nil)
		},
		Check: func(Server) error { return nil },
		Browse: func(ctx context.Context, update func([]discovery.Candidate)) error {
			if f.browse != nil {
				return f.browse(ctx, update)
			}
			return nil
		},
	})
	f.apiFor = apiFor
	return f
}

func (f *lanFixture) apiForServer(server Server) *lanServerAPI { return f.apiFor(server) }

func (f *lanFixture) addServer(t *testing.T, name, addr string) Server {
	t.Helper()
	server, err := NewServer(name, addr)
	if err != nil {
		t.Fatal(err)
	}
	server, err = f.store.Add(server)
	if err != nil {
		t.Fatal(err)
	}
	return server
}

func (f *lanFixture) login(t *testing.T, tt *ui.Tester, username, password string) {
	t.Helper()
	waitForText(t, tt, "Welcome back")
	if err := tt.Focus("Username"); err != nil {
		t.Fatal(err)
	}
	tt.Type(username)
	if err := tt.Focus("Password"); err != nil {
		t.Fatal(err)
	}
	tt.Type(password)
	if err := tt.Click("Sign in"); err != nil {
		t.Fatalf("sign in: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Home")
}

func TestLANFirstRunAddsServer(t *testing.T) {
	f := newLANFixture(t)
	tt := ui.NewTester(f.lan.View, 390, 844)
	waitForText(t, tt, "Connect to a server")
	if err := tt.Focus("Server address"); err != nil {
		t.Fatal(err)
	}
	tt.Type("192.168.1.10:27402")
	if err := tt.Click("Save server"); err != nil {
		t.Fatalf("save: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Welcome back")

	servers := f.store.List()
	if len(servers) != 1 {
		t.Fatalf("servers = %+v", servers)
	}
	if servers[0].URL != "http://192.168.1.10:27402" {
		t.Fatalf("url = %q", servers[0].URL)
	}
	if f.store.Active() != servers[0].ID {
		t.Fatalf("active = %q", f.store.Active())
	}
	if app := f.lan.ActiveApp(); app == nil || !app.lan {
		t.Fatalf("active app = %+v", app)
	}
}

func TestLANDiscoveredCandidateIsCheckedBeforeSaving(t *testing.T) {
	f := newLANFixture(t)
	checked := make(chan Server, 1)
	f.browse = func(_ context.Context, update func([]discovery.Candidate)) error {
		update([]discovery.Candidate{{
			ID:        "node-1",
			Name:      "Cinema",
			Addresses: []string{"http://192.168.1.20:27402"},
		}})
		return nil
	}
	lan := NewLAN(LANOptions{
		Servers: f.store,
		Tokens:  f.tokens,
		NewApp: func(server Server) *App {
			return newLANApp(f.apiFor(server), f.tokens, server, nil)
		},
		Check: func(server Server) error {
			checked <- server
			return nil
		},
		Browse: f.browse,
	})

	tt := ui.NewTester(lan.View, 390, 844)
	waitForText(t, tt, "Connect to a server")
	if err := tt.Click("Scan for servers"); err != nil {
		t.Fatalf("scan: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Cinema")
	if err := tt.Click("Add Cinema"); err != nil {
		t.Fatalf("add: %v (texts=%q)", err, tt.Texts())
	}
	select {
	case server := <-checked:
		if server.URL != "http://192.168.1.20:27402" {
			t.Fatalf("checked url = %q", server.URL)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("discovered server was not checked")
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(f.store.List()) == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	servers := f.store.List()
	if len(servers) != 1 || servers[0].URL != "http://192.168.1.20:27402" {
		t.Fatalf("servers = %+v", servers)
	}
	if servers[0].Name != "Cinema" {
		t.Fatalf("name = %q", servers[0].Name)
	}
}

func TestLANDiscoveredTriesAllAddresses(t *testing.T) {
	f := newLANFixture(t)
	var checked []string
	lan := NewLAN(LANOptions{
		Servers: f.store,
		Tokens:  f.tokens,
		NewApp: func(server Server) *App {
			return newLANApp(f.apiFor(server), f.tokens, server, nil)
		},
		Check: func(server Server) error {
			checked = append(checked, server.URL)
			if server.URL == "http://192.168.1.20:27402" {
				return errors.New("unreachable")
			}
			return nil
		},
		Browse: func(_ context.Context, update func([]discovery.Candidate)) error {
			update([]discovery.Candidate{{
				ID:   "node-1",
				Name: "Cinema",
				Addresses: []string{
					"http://192.168.1.20:27402",
					"http://192.168.1.21:27402",
				},
			}})
			return nil
		},
	})

	tt := ui.NewTester(lan.View, 390, 844)
	waitForText(t, tt, "Connect to a server")
	if err := tt.Click("Scan for servers"); err != nil {
		t.Fatalf("scan: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Cinema")
	if err := tt.Click("Add Cinema"); err != nil {
		t.Fatalf("add: %v (texts=%q)", err, tt.Texts())
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(f.store.List()) == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	want := []string{"http://192.168.1.20:27402", "http://192.168.1.21:27402"}
	if len(checked) != len(want) || checked[0] != want[0] || checked[1] != want[1] {
		t.Fatalf("checked = %v", checked)
	}
	servers := f.store.List()
	if len(servers) != 1 || servers[0].URL != want[1] {
		t.Fatalf("servers = %+v", servers)
	}
}

func TestLANDiscoveredFailureIsNotSaved(t *testing.T) {
	f := newLANFixture(t)
	lan := NewLAN(LANOptions{
		Servers: f.store,
		Tokens:  f.tokens,
		NewApp: func(server Server) *App {
			return newLANApp(f.apiFor(server), f.tokens, server, nil)
		},
		Check: func(Server) error { return errors.New("unreachable") },
		Browse: func(_ context.Context, update func([]discovery.Candidate)) error {
			update([]discovery.Candidate{{
				ID:        "node-1",
				Name:      "Cinema",
				Addresses: []string{"http://192.168.1.20:27402"},
			}})
			return nil
		},
	})

	tt := ui.NewTester(lan.View, 390, 844)
	waitForText(t, tt, "Connect to a server")
	if err := tt.Click("Scan for servers"); err != nil {
		t.Fatalf("scan: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Cinema")
	if err := tt.Click("Add Cinema"); err != nil {
		t.Fatalf("add: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Cannot reach the server.")
	if len(f.store.List()) != 0 {
		t.Fatalf("unreachable candidate was saved: %+v", f.store.List())
	}
	if lan.ActiveApp() != nil {
		t.Fatal("unreachable candidate should not connect")
	}
}

func TestLANDiscoveryErrorIsShown(t *testing.T) {
	lan := NewLAN(LANOptions{
		Servers: NewMemoryServerStore(),
		Tokens:  &MemoryTokenStore{},
		Check:   func(Server) error { return nil },
		Browse: func(context.Context, func([]discovery.Candidate)) error {
			return errors.New("no multicast")
		},
	})
	tt := ui.NewTester(lan.View, 390, 844)
	waitForText(t, tt, "Connect to a server")
	if err := tt.Click("Scan for servers"); err != nil {
		t.Fatalf("scan: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Could not scan this network.")
}

func TestLANSwitchesServersAndKeepsTokens(t *testing.T) {
	f := newLANFixture(t)
	alpha := f.addServer(t, "Alpha", "alpha.local:27402")
	beta := f.addServer(t, "Beta", "beta.local:27402")
	if err := f.store.SetActive(alpha.ID); err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(f.lan.View, 390, 844)
	f.login(t, tt, "alice", "secret")
	if f.tokens.Get(alpha.ID) == "" {
		t.Fatal("alpha token not stored")
	}

	f.lan.managing.Set(true)
	tt.Frame()
	waitForText(t, tt, "Servers")
	if err := tt.Click("Connect Beta"); err != nil {
		t.Fatalf("connect beta: %v (texts=%q)", err, tt.Texts())
	}
	f.login(t, tt, "alice", "secret")
	if f.tokens.Get(beta.ID) == "" {
		t.Fatal("beta token not stored")
	}
	if f.tokens.Get(alpha.ID) == f.tokens.Get(beta.ID) {
		t.Fatalf("tokens collide: %q", f.tokens.Get(alpha.ID))
	}

	f.lan.managing.Set(true)
	tt.Frame()
	waitForText(t, tt, "Servers")
	if err := tt.Click("Connect Alpha"); err != nil {
		t.Fatalf("connect alpha: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Home")
	if app := f.lan.ActiveApp(); app == nil || app.User() == nil || app.User().Username != "alice" {
		t.Fatalf("alpha session not restored: %+v", app)
	}
}

func TestLANUnreachableKeepsSessionAndRetries(t *testing.T) {
	f := newLANFixture(t)
	alpha := f.addServer(t, "Alpha", "alpha.local:27402")
	if err := f.store.SetActive(alpha.ID); err != nil {
		t.Fatal(err)
	}
	api := f.apiForServer(alpha)
	api.users["tok-saved"] = &client.User{ID: "u1", Username: "alice", Role: "user"}
	f.tokens.Set(alpha.ID, "tok-saved")
	api.setStatusErr(errors.New("dial tcp: connection refused"))

	tt := ui.NewTester(f.lan.View, 390, 844)
	waitForText(t, tt, "Cannot reach the server.")
	if f.tokens.Get(alpha.ID) != "tok-saved" {
		t.Fatal("unreachable server must not clear the session")
	}

	api.setStatusErr(nil)
	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("retry: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Home")
}

func TestLANAdminHidesLibraryCreation(t *testing.T) {
	f := newLANFixture(t)
	alpha := f.addServer(t, "Alpha", "alpha.local:27402")
	if err := f.store.SetActive(alpha.ID); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(f.lan.View, 390, 844)
	f.login(t, tt, "admin", "secret1")

	app := f.lan.ActiveApp()
	app.router.Push("/admin/libraries")
	waitForText(t, tt, "Libraries are created on the server, in its web admin.")
	if tt.HasText("New library") {
		t.Errorf("LAN client must not offer library creation; texts=%q", tt.Texts())
	}
	if !tt.HasText("Movies") {
		t.Errorf("library list should still render; texts=%q", tt.Texts())
	}
}

func TestLANTestConnectionFeedback(t *testing.T) {
	called := make(chan struct{}, 1)
	lan := NewLAN(LANOptions{
		Servers: NewMemoryServerStore(),
		Tokens:  &MemoryTokenStore{},
		Check: func(Server) error {
			called <- struct{}{}
			return nil
		},
	})
	tt := ui.NewTester(lan.View, 390, 844)
	waitForText(t, tt, "Connect to a server")
	if err := tt.Focus("Server address"); err != nil {
		t.Fatal(err)
	}
	tt.Type("alpha.local:27402")
	if err := tt.Click("Test connection"); err != nil {
		t.Fatalf("test connection: %v (texts=%q)", err, tt.Texts())
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatalf("connection check not invoked; texts=%q", tt.Texts())
	}
	waitForText(t, tt, "Server reachable.")
}

// The server form keeps the self-signed TLS opt-in for an https address.
func TestLANServerSelfSignedChoicePersists(t *testing.T) {
	store := NewMemoryServerStore()
	tokens := &MemoryTokenStore{}
	lan := NewLAN(LANOptions{
		Servers: store,
		Tokens:  tokens,
		NewApp: func(server Server) *App {
			return newLANApp(&fakeAPI{}, tokens, server, fakeResolver{})
		},
		Check: func(Server) error { return nil },
	})
	tt := ui.NewTester(lan.View, 390, 844)
	waitForText(t, tt, "Connect to a server")
	if err := tt.Focus("Server address"); err != nil {
		t.Fatal(err)
	}
	tt.Type("https://media.local:27402")
	tt.Frame()
	if err := tt.Click("Allow a self-signed certificate"); err != nil {
		t.Fatalf("allow self-signed: %v (texts=%q)", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("Save and connect"); err != nil {
		t.Fatalf("save server: %v (texts=%q)", err, tt.Texts())
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(store.List()) == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	servers := store.List()
	if len(servers) != 1 {
		t.Fatalf("servers = %+v", servers)
	}
	if !servers[0].SelfSignedTLS {
		t.Fatalf("server = %+v, want the self-signed choice", servers[0])
	}
}
