package discovery

import (
	"errors"
	"net"
	"testing"
)

type fakeMDNSServer struct{ closed int }

func (s *fakeMDNSServer) Shutdown() { s.closed++ }

func TestMDNSAdvertiserStartAndClose(t *testing.T) {
	server := &fakeMDNSServer{}
	advertiser := &MDNSAdvertiser{
		interfaces: func(string) ([]net.Interface, error) {
			return []net.Interface{{Index: 1, Name: "eth0"}}, nil
		},
		register: func(instance, service, domain string, port int, text []string, ifaces []net.Interface) (mdnsServer, error) {
			if instance != "fyom-a1b2c3d4" || service != ServiceType || domain != ServiceDomain {
				t.Fatalf("register args = %q %q %q", instance, service, domain)
			}
			if port != 27402 {
				t.Fatalf("port = %d", port)
			}
			id, name := ParseTXT(text)
			if id != "A1B2C3D4-E5F6" || name != "Cinema" {
				t.Fatalf("TXT = %q", text)
			}
			if len(ifaces) != 1 || ifaces[0].Name != "eth0" {
				t.Fatalf("ifaces = %v", ifaces)
			}
			return server, nil
		},
	}

	node := Node{ID: "A1B2C3D4-E5F6", Name: " Cinema ", Port: 27402}
	if err := advertiser.Start(node); err != nil {
		t.Fatal(err)
	}
	if err := advertiser.Start(node); err != nil {
		t.Fatal(err)
	}
	if err := advertiser.Close(); err != nil {
		t.Fatal(err)
	}
	if err := advertiser.Close(); err != nil {
		t.Fatal(err)
	}
	if server.closed != 1 {
		t.Fatalf("Shutdown calls = %d", server.closed)
	}
}

func TestMDNSAdvertiserRejectsBadNode(t *testing.T) {
	advertiser := NewMDNSAdvertiser()
	if err := advertiser.Start(Node{Port: 27402}); err == nil {
		t.Fatal("expected missing id error")
	}
	if err := advertiser.Start(Node{ID: "id", Port: 70000}); err == nil {
		t.Fatal("expected invalid port error")
	}
}

func TestMDNSAdvertiserNoInterfaces(t *testing.T) {
	advertiser := &MDNSAdvertiser{
		interfaces: func(string) ([]net.Interface, error) { return nil, nil },
	}
	if err := advertiser.Start(Node{ID: "id", Port: 27402}); !errors.Is(err, ErrNoInterfaces) {
		t.Fatalf("err = %v", err)
	}
}

func TestMDNSAdvertiserRegisterError(t *testing.T) {
	want := errors.New("register failed")
	advertiser := &MDNSAdvertiser{
		interfaces: func(string) ([]net.Interface, error) {
			return []net.Interface{{Index: 1}}, nil
		},
		register: func(string, string, string, int, []string, []net.Interface) (mdnsServer, error) {
			return nil, want
		},
	}
	if err := advertiser.Start(Node{ID: "id", Port: 27402}); !errors.Is(err, want) {
		t.Fatalf("err = %v", err)
	}
}
