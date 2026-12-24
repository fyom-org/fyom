package discovery

import (
	"errors"
	"fmt"
	"net"
	"sync"

	"github.com/grandcat/zeroconf"
)

// ErrNoInterfaces means the host has no usable LAN interface.
var ErrNoInterfaces = errors.New("no multicast network interfaces")

// Advertiser starts and stops LAN service advertisement.
type Advertiser interface {
	Start(node Node) error
	Close() error
}

type mdnsServer interface {
	Shutdown()
}

type registerFunc func(instance, service, domain string, port int, text []string, ifaces []net.Interface) (mdnsServer, error)

type interfacesFunc func(host string) ([]net.Interface, error)

// MDNSAdvertiser publishes a fyom node through DNS-SD/mDNS.
type MDNSAdvertiser struct {
	mu         sync.Mutex
	server     mdnsServer
	register   registerFunc
	interfaces interfacesFunc
}

// NewMDNSAdvertiser builds a DNS-SD advertiser.
func NewMDNSAdvertiser() *MDNSAdvertiser {
	return &MDNSAdvertiser{
		register: func(instance, service, domain string, port int, text []string, ifaces []net.Interface) (mdnsServer, error) {
			return zeroconf.Register(instance, service, domain, port, text, ifaces)
		},
		interfaces: interfacesForHost,
	}
}

// Start announces node. It is idempotent; a second Start while already
// advertising is a no-op.
func (a *MDNSAdvertiser) Start(node Node) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.server != nil {
		return nil
	}
	if node.ID == "" {
		return errors.New("discovery node id is required")
	}
	if node.Port < 1 || node.Port > 65535 {
		return fmt.Errorf("invalid discovery port %d", node.Port)
	}

	ifaces, err := a.interfaces(node.Host)
	if err != nil {
		return err
	}
	if len(ifaces) == 0 {
		return ErrNoInterfaces
	}

	node.Name = NormalizeName(node.Name)
	server, err := a.register(
		ServiceInstance(node.ID),
		ServiceType,
		ServiceDomain,
		node.Port,
		EncodeTXT(node),
		ifaces,
	)
	if err != nil {
		return fmt.Errorf("register mDNS service: %w", err)
	}
	a.server = server
	return nil
}

// Close withdraws the announcement. It is safe to call more than once.
func (a *MDNSAdvertiser) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.server == nil {
		return nil
	}
	server := a.server
	a.server = nil
	server.Shutdown()
	return nil
}
