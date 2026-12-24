// Package discovery advertises and discovers fyom nodes on a local
// network. Discovery is a hint for adding a server; it never grants
// trust or bypasses the normal authentication flow.
package discovery

import (
	"strings"
	"unicode/utf8"
)

const (
	// ServiceType is the DNS-SD service advertised by fyom servers.
	ServiceType = "_fyom._tcp"
	// ServiceDomain is the mDNS local domain.
	ServiceDomain = "local."
	// ProtocolVersion is the TXT schema version.
	ProtocolVersion = "1"

	maxNameBytes = 63
)

// Node is the identity a fyom server advertises on the LAN.
type Node struct {
	ID   string
	Name string
	Port int
	// Host limits advertisement to the configured listen address. An
	// empty value or an unspecified address (0.0.0.0, ::) advertises
	// every eligible LAN interface.
	Host string
}

// DisplayName resolves the advertised name: the configured value wins,
// then the host name, then a stable fallback.
func DisplayName(configured, hostname string) string {
	if name := NormalizeName(configured); name != "" {
		return name
	}
	if name := NormalizeName(hostname); name != "" {
		return name
	}
	return "fyom"
}

// NormalizeName trims a display name, removes control characters, and
// bounds it to a single DNS-SD label. Empty input stays empty.
func NormalizeName(name string) string {
	name = strings.ToValidUTF8(name, "�")
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	return truncateUTF8(name, maxNameBytes)
}

// ServiceInstance returns a DNS-SD instance name for a node id. The id
// is expected to be a UUID; the short prefix keeps the label readable
// while remaining stable across restarts.
func ServiceInstance(id string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(id) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
		if b.Len() == 8 {
			break
		}
	}
	if b.Len() == 0 {
		return "fyom-node"
	}
	return "fyom-" + b.String()
}

// EncodeTXT builds the versioned TXT record for a node. It contains no
// addresses or credentials; the transport address comes from DNS-SD.
func EncodeTXT(node Node) []string {
	return []string{
		"v=" + ProtocolVersion,
		"id=" + node.ID,
		"name=" + NormalizeName(node.Name),
	}
}

// ParseTXT extracts the node id and name from a TXT record. Unknown
// keys are ignored so newer records stay readable by older clients.
func ParseTXT(entries []string) (id, name string) {
	for _, entry := range entries {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "id":
			id = truncateUTF8(strings.TrimSpace(value), maxNameBytes)
		case "name":
			name = NormalizeName(value)
		}
	}
	return id, name
}

func truncateUTF8(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}
