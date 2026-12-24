package discovery

import (
	"reflect"
	"testing"
)

func TestNormalizeCandidates(t *testing.T) {
	candidates := []Candidate{
		{
			ID:   " node-1 ",
			Name: " Cinema ",
			Addresses: []string{
				"http://192.168.1.2:27402/",
				"http://192.168.1.2:27402",
				"http://127.0.0.1:27402",
				"http://[fe80::1]:27402",
				"ftp://192.168.1.2:27402",
				"not a url",
			},
		},
		{ID: "empty", Name: "Empty", Addresses: []string{"http://127.0.0.1:27402"}},
	}
	got := NormalizeCandidates(candidates)
	want := []Candidate{{
		ID:        "node-1",
		Name:      "Cinema",
		Addresses: []string{"http://192.168.1.2:27402"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NormalizeCandidates = %+v, want %+v", got, want)
	}
}

func TestNormalizeCandidatesKeepsHTTPS(t *testing.T) {
	got := NormalizeCandidates([]Candidate{{
		ID:        "secure",
		Addresses: []string{"https://media.local:8443/base/"},
	}})
	want := []string{"https://media.local:8443/base"}
	if len(got) != 1 || !reflect.DeepEqual(got[0].Addresses, want) {
		t.Fatalf("candidates = %+v", got)
	}
}
