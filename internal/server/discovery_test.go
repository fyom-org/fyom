package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/fyom-org/fyom/internal/config"
	"github.com/fyom-org/fyom/internal/discovery"
	"github.com/fyom-org/fyom/internal/repository"
)

type fakeAdvertiser struct {
	started  []discovery.Node
	closed   int
	startErr error
}

func (a *fakeAdvertiser) Start(node discovery.Node) error {
	a.started = append(a.started, node)
	return a.startErr
}

func (a *fakeAdvertiser) Close() error {
	a.closed++
	return nil
}

func newDiscoveryTestServer(t *testing.T, advertiser discovery.Advertiser) *Server {
	t.Helper()
	db, err := repository.Open(filepath.Join(t.TempDir(), "fyom.db"), 5, 2, 60)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	cfg := &config.Config{
		Server: config.Server{Host: "127.0.0.1", Port: 0},
		Auth:   config.Auth{JWTSecret: "test-secret", TokenExpiry: 24},
	}
	return New(cfg, slog.Default(), db, "test", "abc123", "now", "go1.26",
		WithDiscovery(advertiser, discovery.Node{ID: "node-1", Name: "Cinema"}))
}

func TestServerStartsDiscoveryAfterListening(t *testing.T) {
	advertiser := &fakeAdvertiser{}
	srv := newDiscoveryTestServer(t, advertiser)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	srv.httpServer.Addr = ln.Addr().String()
	if srv.discoveryNode.Port == 0 {
		srv.discoveryNode.Port = ln.Addr().(*net.TCPAddr).Port
	}
	serveErrors := srv.startServing(ln)
	srv.startDiscovery()

	if len(advertiser.started) != 1 {
		t.Fatalf("Start calls = %d", len(advertiser.started))
	}
	node := advertiser.started[0]
	if node.ID != "node-1" || node.Name != "Cinema" || node.Port == 0 {
		t.Fatalf("node = %+v", node)
	}

	srv.stopDiscovery()
	if advertiser.closed != 1 {
		t.Fatalf("Close calls = %d", advertiser.closed)
	}

	_ = srv.httpServer.Close()
	select {
	case err := <-serveErrors:
		if err != nil {
			t.Fatalf("http server error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("http server did not stop")
	}
}

func TestServerListenFailureDoesNotStartDiscovery(t *testing.T) {
	advertiser := &fakeAdvertiser{}
	srv := newDiscoveryTestServer(t, advertiser)
	srv.httpServer.Addr = "127.0.0.1:-1"

	if err := srv.Run(); err == nil {
		t.Fatal("expected listen error")
	}
	if len(advertiser.started) != 0 {
		t.Fatalf("discovery started after listen failure: %+v", advertiser.started)
	}
}

func TestServerDiscoveryFailureIsNonFatal(t *testing.T) {
	advertiser := &fakeAdvertiser{startErr: errors.New("no multicast")}
	srv := newDiscoveryTestServer(t, advertiser)
	srv.startDiscovery()
	if len(advertiser.started) != 1 {
		t.Fatalf("Start calls = %d", len(advertiser.started))
	}
}

func TestServerShutdownWithoutDiscovery(t *testing.T) {
	srv := newDiscoveryTestServer(t, nil)
	done := make(chan struct{})
	go func() {
		srv.shutdown(context.Background())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not complete")
	}
}
