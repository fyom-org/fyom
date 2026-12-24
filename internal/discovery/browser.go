package discovery

import (
	"context"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/grandcat/zeroconf"
)

const (
	// BrowseTimeout bounds a single user-initiated scan.
	BrowseTimeout = 4 * time.Second
)

// Candidate is a server discovered on the LAN. A candidate is a hint
// for the add-server flow, not a trusted identity.
type Candidate struct {
	ID        string
	Name      string
	Addresses []string
}

// DisplayName returns the advertised name or the first address.
func (c Candidate) DisplayName() string {
	if c.Name != "" {
		return c.Name
	}
	if c.ID != "" {
		return c.ID
	}
	if len(c.Addresses) > 0 {
		return c.Addresses[0]
	}
	return "fyom"
}

// Browser discovers fyom services on the local network.
type Browser interface {
	Browse(ctx context.Context, onUpdate func([]Candidate)) error
}

type resolver interface {
	Browse(ctx context.Context, service, domain string, entries chan<- *zeroconf.ServiceEntry) error
}

type resolverFactory func(ifaces []net.Interface) (resolver, error)

// MDNSBrowser discovers fyom servers through DNS-SD/mDNS.
type MDNSBrowser struct {
	newResolver resolverFactory
	interfaces  interfacesFunc
	timeout     time.Duration
}

// NewMDNSBrowser builds a DNS-SD browser.
func NewMDNSBrowser() *MDNSBrowser {
	return &MDNSBrowser{
		newResolver: func(ifaces []net.Interface) (resolver, error) {
			return zeroconf.NewResolver(zeroconf.SelectIfaces(ifaces))
		},
		interfaces: interfacesForHost,
		timeout:    BrowseTimeout,
	}
}

// Browse scans until the context is done or the browser timeout
// elapses. onUpdate receives a snapshot whenever the candidate set
// changes; the final snapshot is always sent before returning.
func (b *MDNSBrowser) Browse(ctx context.Context, onUpdate func([]Candidate)) error {
	if onUpdate == nil {
		return nil
	}
	ifaces, err := b.interfaces("")
	if err != nil {
		return err
	}
	if len(ifaces) == 0 {
		return ErrNoInterfaces
	}

	resolver, err := b.newResolver(ifaces)
	if err != nil {
		return err
	}

	entries := make(chan *zeroconf.ServiceEntry, 32)
	timeout := b.timeout
	if timeout <= 0 {
		timeout = BrowseTimeout
	}
	scanCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := resolver.Browse(scanCtx, ServiceType, ServiceDomain, entries); err != nil {
		return err
	}

	byID := make(map[string]Candidate)
	last := ""
	publish := func() {
		candidates := sortedCandidates(byID)
		signature := candidatesSignature(candidates)
		if signature == last {
			return
		}
		last = signature
		onUpdate(candidates)
	}

	for {
		select {
		case entry, ok := <-entries:
			if !ok {
				publish()
				return nil
			}
			candidate, ok := candidateFromEntry(entry)
			if !ok {
				continue
			}
			mergeCandidate(byID, candidate)
			publish()
		case <-scanCtx.Done():
			publish()
			return nil
		}
	}
}

func candidateFromEntry(entry *zeroconf.ServiceEntry) (Candidate, bool) {
	if entry == nil || entry.Port < 1 || entry.Port > 65535 {
		return Candidate{}, false
	}
	id, name := ParseTXT(entry.Text)
	if id == "" {
		// A malformed record cannot be correlated across scans, but its
		// address is still a valid manual-server candidate.
		id = entry.HostName
	}
	candidate := Candidate{
		ID:   id,
		Name: name,
	}
	for _, ip := range entry.AddrIPv4 {
		candidate.Addresses = appendAddress(candidate.Addresses, ip, entry.Port)
	}
	for _, ip := range entry.AddrIPv6 {
		candidate.Addresses = appendAddress(candidate.Addresses, ip, entry.Port)
	}
	if len(candidate.Addresses) == 0 {
		return Candidate{}, false
	}
	return candidate, true
}

func appendAddress(addresses []string, ip net.IP, port int) []string {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return addresses
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsLinkLocalUnicast() || !addr.IsValid() {
		return addresses
	}
	url := "http://" + netip.AddrPortFrom(addr, uint16(port)).String()
	for _, existing := range addresses {
		if existing == url {
			return addresses
		}
	}
	return append(addresses, url)
}

func mergeCandidate(byID map[string]Candidate, candidate Candidate) {
	existing, ok := byID[candidate.ID]
	if !ok {
		byID[candidate.ID] = candidate
		return
	}
	if existing.Name == "" {
		existing.Name = candidate.Name
	}
	for _, address := range candidate.Addresses {
		if !containsString(existing.Addresses, address) {
			existing.Addresses = append(existing.Addresses, address)
		}
	}
	sort.Strings(existing.Addresses)
	byID[candidate.ID] = existing
}

func sortedCandidates(byID map[string]Candidate) []Candidate {
	candidates := make([]Candidate, 0, len(byID))
	for _, candidate := range byID {
		if len(candidate.Addresses) > 0 {
			candidates = append(candidates, candidate)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		left := strings.ToLower(candidates[i].DisplayName())
		right := strings.ToLower(candidates[j].DisplayName())
		if left == right {
			return candidates[i].ID < candidates[j].ID
		}
		return left < right
	})
	return candidates
}

func candidatesSignature(candidates []Candidate) string {
	var b strings.Builder
	for _, candidate := range candidates {
		b.WriteString(candidate.ID)
		b.WriteByte('|')
		b.WriteString(candidate.Name)
		for _, address := range candidate.Addresses {
			b.WriteByte('|')
			b.WriteString(address)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
