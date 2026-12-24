package discovery

import (
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/grandcat/zeroconf"
)

type fakeResolver struct {
	entries chan<- *zeroconf.ServiceEntry
}

func (r *fakeResolver) Browse(_ context.Context, service, domain string, entries chan<- *zeroconf.ServiceEntry) error {
	if service != ServiceType || domain != ServiceDomain {
		return &resolverArgsError{service: service, domain: domain}
	}
	r.entries = entries
	return nil
}

type resolverArgsError struct {
	service string
	domain  string
}

func (e *resolverArgsError) Error() string {
	return "wrong browse args: " + e.service + " " + e.domain
}

func TestCandidateFromEntry(t *testing.T) {
	entry := &zeroconf.ServiceEntry{
		HostName: "cinema.local.",
		Port:     27402,
		Text:     []string{"v=1", "id=node-1", "name=Cinema"},
		AddrIPv4: []net.IP{net.ParseIP("192.168.1.20"), net.ParseIP("127.0.0.1")},
		AddrIPv6: []net.IP{net.ParseIP("fe80::1"), net.ParseIP("fd00::20")},
	}
	candidate, ok := candidateFromEntry(entry)
	if !ok {
		t.Fatal("candidateFromEntry rejected valid entry")
	}
	want := Candidate{
		ID:        "node-1",
		Name:      "Cinema",
		Addresses: []string{"http://192.168.1.20:27402", "http://[fd00::20]:27402"},
	}
	if !reflect.DeepEqual(candidate, want) {
		t.Fatalf("candidate = %+v, want %+v", candidate, want)
	}
}

func TestCandidateFromEntryUsesHostnameWithoutID(t *testing.T) {
	entry := &zeroconf.ServiceEntry{
		HostName: "legacy.local.",
		Port:     27402,
		AddrIPv4: []net.IP{net.ParseIP("192.168.1.21")},
	}
	candidate, ok := candidateFromEntry(entry)
	if !ok {
		t.Fatal("candidateFromEntry rejected valid entry")
	}
	if candidate.ID != "legacy.local." {
		t.Fatalf("id = %q", candidate.ID)
	}
	if candidate.DisplayName() != "legacy.local." {
		t.Fatalf("display name = %q", candidate.DisplayName())
	}
}

func TestMergeAndSortCandidates(t *testing.T) {
	byID := map[string]Candidate{}
	mergeCandidate(byID, Candidate{ID: "b", Name: "Beta", Addresses: []string{"http://192.168.1.2:27402"}})
	mergeCandidate(byID, Candidate{ID: "a", Name: "Alpha", Addresses: []string{"http://192.168.1.3:27402"}})
	mergeCandidate(byID, Candidate{ID: "b", Name: "", Addresses: []string{"http://192.168.1.4:27402", "http://192.168.1.2:27402"}})

	got := sortedCandidates(byID)
	if len(got) != 2 {
		t.Fatalf("candidates = %+v", got)
	}
	if got[0].Name != "Alpha" || got[1].Name != "Beta" {
		t.Fatalf("order = %+v", got)
	}
	want := []string{"http://192.168.1.2:27402", "http://192.168.1.4:27402"}
	if !reflect.DeepEqual(got[1].Addresses, want) {
		t.Fatalf("merged addresses = %v", got[1].Addresses)
	}
}

func TestMDNSBrowserPublishesSnapshots(t *testing.T) {
	fake := &fakeResolver{}
	browser := &MDNSBrowser{
		interfaces: func(string) ([]net.Interface, error) {
			return []net.Interface{{Index: 1, Name: "eth0"}}, nil
		},
		newResolver: func([]net.Interface) (resolver, error) { return fake, nil },
		timeout:     20 * time.Millisecond,
	}
	var snapshots [][]Candidate
	done := make(chan error, 1)
	go func() {
		done <- browser.Browse(context.Background(), func(candidates []Candidate) {
			snapshots = append(snapshots, append([]Candidate(nil), candidates...))
		})
	}()

	deadline := time.Now().Add(time.Second)
	for fake.entries == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if fake.entries == nil {
		t.Fatal("resolver did not start")
	}
	fake.entries <- &zeroconf.ServiceEntry{
		HostName: "beta.local.",
		Port:     27402,
		Text:     []string{"id=beta", "name=Beta"},
		AddrIPv4: []net.IP{net.ParseIP("192.168.1.2")},
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("browse did not stop")
	}
	if len(snapshots) == 0 {
		t.Fatal("no snapshots")
	}
	last := snapshots[len(snapshots)-1]
	if len(last) != 1 || last[0].ID != "beta" || last[0].Name != "Beta" {
		t.Fatalf("last snapshot = %+v", last)
	}
}

func TestMDNSBrowserNoInterfaces(t *testing.T) {
	browser := &MDNSBrowser{
		interfaces: func(string) ([]net.Interface, error) { return nil, nil },
	}
	err := browser.Browse(context.Background(), func([]Candidate) {})
	if !errors.Is(err, ErrNoInterfaces) {
		t.Fatalf("err = %v", err)
	}
}

func TestMDNSBrowserNilCallback(t *testing.T) {
	browser := NewMDNSBrowser()
	if err := browser.Browse(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}
