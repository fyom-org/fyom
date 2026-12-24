package desktopui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/discovery"
)

func TestLANDesktopStartsWithLocalAndSwitchesServers(t *testing.T) {
	store := NewMemoryServerStore()
	tokens := &MemoryTokenStore{}
	localAPI := newLANServerAPI("local")
	remoteAPI := newLANServerAPI("beta")
	beta, err := NewServer("Beta", "beta.local:27402")
	if err != nil {
		t.Fatal(err)
	}
	beta, err = store.Add(beta)
	if err != nil {
		t.Fatal(err)
	}

	lan := NewLAN(LANOptions{
		Servers: store,
		Tokens:  tokens,
		NewApp: func(server Server) *App {
			return newLANApp(remoteAPI, tokens, server, nil)
		},
		LocalApp: func() *App {
			return NewLocalApp(localAPI, tokens, nil)
		},
		Check: func(Server) error { return nil },
		Browse: func(context.Context, func([]discovery.Candidate)) error {
			return nil
		},
	})
	tt := ui.NewTester(lan.View, 1000, 700)
	waitForText(t, tt, "Welcome back")

	local := lan.ActiveApp()
	if local == nil || local.server.ID != LocalServerID || local.lan {
		t.Fatalf("first launch must use the standalone local app: %+v", local)
	}
	if store.Active() != LocalServerID {
		t.Fatalf("active = %q, want local", store.Active())
	}
	if !tt.HasText("This device · Standalone") {
		t.Fatalf("local server identity missing; texts=%q", tt.Texts())
	}

	// Standalone mode keeps full local administration.
	loginAs(t, tt, "admin", "secret1")
	waitForText(t, tt, "Home")
	local.router.Push("/admin/libraries")
	waitForText(t, tt, "New library")
	local.router.Push("/profile")
	waitForText(t, tt, "Change server")

	clickWithScroll(t, tt, "Change server")
	waitForText(t, tt, "Beta")
	if !tt.HasText("This device") {
		t.Fatalf("local entry missing from server list; texts=%q", tt.Texts())
	}
	if err := tt.Click("Connect Beta"); err != nil {
		t.Fatalf("connect beta: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Welcome back")
	loginAs(t, tt, "alice", "secret")
	waitForText(t, tt, "Home")

	remote := lan.ActiveApp()
	if remote == nil || !remote.lan || remote.server.ID != beta.ID {
		t.Fatalf("active app is not the remote server: %+v", remote)
	}
	if store.Active() != beta.ID {
		t.Fatalf("active = %q, want %q", store.Active(), beta.ID)
	}

	remote.router.Push("/profile")
	waitForText(t, tt, "Change server")
	clickWithScroll(t, tt, "Change server")
	if err := tt.Click("Connect to this device"); err != nil {
		t.Fatalf("connect local: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Home")
	back := lan.ActiveApp()
	if back == nil || back.lan || back.server.ID != LocalServerID {
		t.Fatalf("did not return to the standalone app: %+v", back)
	}
	if store.Active() != LocalServerID {
		t.Fatalf("active = %q, want local", store.Active())
	}
}

func TestLANDesktopRestoresSavedLocalChoice(t *testing.T) {
	store := NewMemoryServerStore()
	if err := store.SetActive(LocalServerID); err != nil {
		t.Fatal(err)
	}
	lan := NewLAN(LANOptions{
		Servers: store,
		Tokens:  &MemoryTokenStore{},
		LocalApp: func() *App {
			return NewLocalApp(&fakeAPI{}, &MemoryTokenStore{}, nil)
		},
		Check:  func(Server) error { return nil },
		Browse: func(context.Context, func([]discovery.Candidate)) error { return nil },
	})
	tt := ui.NewTester(lan.View, 1000, 700)
	waitForText(t, tt, "Welcome back")
	if app := lan.ActiveApp(); app == nil || app.server.ID != LocalServerID {
		t.Fatalf("saved local choice was not restored: %+v", app)
	}
}

func TestLANDesktopStartsOnServerListWhenRequested(t *testing.T) {
	store := NewMemoryServerStore()
	lan := NewLAN(LANOptions{
		Servers:  store,
		Tokens:   &MemoryTokenStore{},
		LocalApp: func() *App { return NewLocalApp(&fakeAPI{}, &MemoryTokenStore{}, nil) },
		Check:    func(Server) error { return nil },
		Browse:   func(context.Context, func([]discovery.Candidate)) error { return nil },
	})
	lan.ShowServers()
	tt := ui.NewTester(lan.View, 1000, 700)
	waitForText(t, tt, "This device")
	waitForText(t, tt, "Close server list")
}
