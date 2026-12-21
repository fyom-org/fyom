package desktopui

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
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
