package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A self-signed certificate is accepted only when the client opts in,
// and the opt-in covers that server alone: external absolute URLs keep
// the default verification.
func TestSelfSignedTLSIsPerServerOptIn(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/asset") {
			_, _ = io.WriteString(w, "asset-bytes")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":0,"message":"ok","data":{"initialized":true}}`)
	})
	server := httptest.NewTLSServer(handler)
	defer server.Close()
	other := httptest.NewTLSServer(handler)
	defer other.Close()

	ctx := context.Background()
	if _, err := New(server.URL).SystemStatus(ctx); err == nil {
		t.Fatal("default client trusted a self-signed certificate")
	}

	api := NewWithOptions(server.URL, Options{InsecureTLS: true})
	status, err := api.SystemStatus(ctx)
	if err != nil {
		t.Fatalf("opt-in client: %v", err)
	}
	if !status.Initialized {
		t.Fatalf("status = %+v", status)
	}

	data, err := api.FetchBytes(ctx, server.URL+"/asset")
	if err != nil {
		t.Fatalf("same-origin poster: %v", err)
	}
	if string(data) != "asset-bytes" {
		t.Fatalf("bytes = %q", data)
	}

	if _, err := api.FetchBytes(ctx, other.URL+"/asset"); err == nil {
		t.Fatal("external URL used the opt-in and skipped verification")
	}
}
