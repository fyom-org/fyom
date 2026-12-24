package discovery

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDisplayNamePrecedence(t *testing.T) {
	if got := DisplayName("  Living Room  ", "host"); got != "Living Room" {
		t.Fatalf("configured name = %q", got)
	}
	if got := DisplayName("", "  host  "); got != "host" {
		t.Fatalf("hostname = %q", got)
	}
	if got := DisplayName("\x00", ""); got != "fyom" {
		t.Fatalf("fallback = %q", got)
	}
}

func TestNormalizeNameRemovesControlsAndTruncatesUTF8(t *testing.T) {
	got := NormalizeName("  Living\n\tRoom  ")
	if got != "Living Room" {
		t.Fatalf("NormalizeName = %q", got)
	}
	if !utf8.ValidString(NormalizeName(strings.Repeat("影", 40))) {
		t.Fatal("truncated name is not valid UTF-8")
	}
	if n := len(NormalizeName(strings.Repeat("影", 40))); n > maxNameBytes {
		t.Fatalf("name length = %d, want <= %d", n, maxNameBytes)
	}
}

func TestServiceInstance(t *testing.T) {
	if got := ServiceInstance("A1B2C3D4-E5F6-7890-ABCD-EF1234567890"); got != "fyom-a1b2c3d4" {
		t.Fatalf("ServiceInstance = %q", got)
	}
	if got := ServiceInstance("---"); got != "fyom-node" {
		t.Fatalf("ServiceInstance fallback = %q", got)
	}
}

func TestEncodeAndParseTXT(t *testing.T) {
	node := Node{ID: "node-1", Name: " Living   Room ", Port: 27402}
	encoded := EncodeTXT(node)
	if len(encoded) != 3 {
		t.Fatalf("len(EncodeTXT) = %d", len(encoded))
	}

	id, name := ParseTXT(append(encoded, "future=ignored"))
	if id != "node-1" || name != "Living Room" {
		t.Fatalf("ParseTXT = %q, %q", id, name)
	}
}

func TestParseTXTHandlesCaseAndMissingKeys(t *testing.T) {
	id, name := ParseTXT([]string{"ID=abc", "Name=Cinema", "malformed"})
	if id != "abc" || name != "Cinema" {
		t.Fatalf("ParseTXT = %q, %q", id, name)
	}
}
