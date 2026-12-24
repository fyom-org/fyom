package discovery

import (
	"net"
	"net/url"
	"sort"
	"strings"
)

// NormalizeCandidates cleans candidates supplied by a platform-native
// browser. It keeps only reachable-looking HTTP(S) addresses, removes
// loopback/link-local literals, deduplicates them, and drops candidates
// with nothing left to try.
func NormalizeCandidates(candidates []Candidate) []Candidate {
	out := make([]Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		candidate.ID = strings.TrimSpace(candidate.ID)
		candidate.Name = strings.TrimSpace(candidate.Name)
		addresses := make([]string, 0, len(candidate.Addresses))
		seen := make(map[string]bool)
		for _, raw := range candidate.Addresses {
			address, ok := normalizeCandidateAddress(raw)
			if !ok || seen[address] {
				continue
			}
			seen[address] = true
			addresses = append(addresses, address)
		}
		if len(addresses) == 0 {
			continue
		}
		sort.Strings(addresses)
		candidate.Addresses = addresses
		out = append(out, candidate)
	}
	return out
}

func normalizeCandidateAddress(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	host := u.Hostname()
	if zone := strings.LastIndex(host, "%"); zone >= 0 {
		host = host[:zone]
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()) {
		return "", false
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String(), true
}
