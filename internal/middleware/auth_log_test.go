package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func captureSlog(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func TestAuthMiddlewareLogsRejections(t *testing.T) {
	buf := captureSlog(t)
	handler := AuthMiddlewareWithUserRepo("test-secret", nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name   string
		header string
		reason string
	}{
		{"missing header", "", "missing_auth_header"},
		{"malformed header", "Token abc", "invalid_auth_header"},
		{"invalid token", "Bearer not-a-jwt", "token_invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf.Reset()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/library", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d", rec.Code)
			}
			if !strings.Contains(buf.String(), `"reason":"`+tc.reason+`"`) {
				t.Fatalf("expected auth_rejected reason %q in log, got: %s", tc.reason, buf.String())
			}
		})
	}
}
