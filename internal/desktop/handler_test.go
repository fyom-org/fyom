package desktop

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()

	assets := fstest.MapFS{
		"dist/index.html":        &fstest.MapFile{Data: []byte("<html>index</html>")},
		"dist/assets/app.js":     &fstest.MapFile{Data: []byte("console.log('app')")},
		"dist/assets/erika.wasm": &fstest.MapFile{Data: []byte{0x00, 0x61, 0x73, 0x6d}},
	}
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("api:" + r.URL.Path))
	})

	handler, err := NewHandler(HandlerOptions{API: api, Assets: assets})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return handler
}

// Regression: GET / must answer 200 with index.html, not the 301 redirect
// http.FileServer issues for /index.html. WebKitGTK does not follow that
// redirect on custom-scheme loads, leaving a blank window.
func TestNewHandler_RootServesIndexWithoutRedirect(t *testing.T) {
	handler := newTestHandler(t)

	for _, target := range []string{"/", "/index.html"} {
		req := httptest.NewRequest("GET", target, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: expected 200, got %d", target, w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("GET %s: expected text/html, got %q", target, ct)
		}
		if !strings.Contains(w.Body.String(), "index") {
			t.Fatalf("GET %s: expected index.html content, got: %s", target, w.Body.String())
		}
	}
}

func TestNewHandler_SPAAallbackServesIndex(t *testing.T) {
	handler := newTestHandler(t)

	req := httptest.NewRequest("GET", "/some/spa/route", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "index") {
		t.Fatalf("expected index.html fallback, got: %s", w.Body.String())
	}
}

func TestNewHandler_ServesStaticAsset(t *testing.T) {
	handler := newTestHandler(t)

	req := httptest.NewRequest("GET", "/assets/app.js", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "console.log") {
		t.Fatalf("expected app.js content, got: %s", w.Body.String())
	}
}

func TestNewHandler_APIRequestsRouted(t *testing.T) {
	handler := newTestHandler(t)

	req := httptest.NewRequest("GET", "/api/v1/health", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "api:/api/v1/health") {
		t.Fatalf("expected API handler response, got: %s", w.Body.String())
	}
}

func TestNewHandler_ServesWasmWithWasmMime(t *testing.T) {
	handler := newTestHandler(t)

	req := httptest.NewRequest("GET", "/assets/erika.wasm", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/wasm" {
		t.Fatalf("expected application/wasm, got: %q", ct)
	}
}
