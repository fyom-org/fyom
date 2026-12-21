package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
)

// APIError is a non-2xx API response carrying the stable error_code.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("api %s (http %d): %s", e.Code, e.Status, e.Message)
	}
	return fmt.Sprintf("api (http %d): %s", e.Status, e.Message)
}

// IsUnauthorized reports HTTP 401 or the unauthorized error_code.
func (e *APIError) IsUnauthorized() bool {
	return e.Status == http.StatusUnauthorized || e.Code == "unauthorized"
}

type envelope struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	ErrorCode string          `json:"error_code,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
}

// Client is a goroutine-safe API client with two transports:
//
//   - In-process (desktop): requests dispatch straight to the Chi
//     http.Handler via a ResponseRecorder, with no TCP listener.
//   - Remote HTTP: requests go to a base URL (talking to a fyom-server,
//     and httptest-based tests).
type Client struct {
	handler     http.Handler // non-nil => in-process transport
	baseURL     string       // used when handler is nil
	plainHTTP   *http.Client // for absolute (e.g. S3 presigned) URLs
	serverHTTP  *http.Client // API requests and same-origin resources
	roundTripMu sync.Mutex

	mu    sync.RWMutex
	token string
}

// NewInProcess returns a client dispatching to an in-process handler
// (DesktopRuntime.HTTPHandler()).
func NewInProcess(handler http.Handler) *Client {
	return &Client{handler: handler, plainHTTP: &http.Client{}, serverHTTP: &http.Client{}}
}

// Options configures a remote client.
type Options struct {
	// InsecureTLS skips certificate verification for the configured
	// server only. It exists for a server with a self-signed
	// certificate, which Go does not accept unless the certificate is
	// in the system store; enabling it weakens every request to that
	// server, so the UI asks per server and says so.
	InsecureTLS bool
}

// New returns a client for a remote fyom-server base URL such as
// "http://host:27402".
func New(baseURL string) *Client {
	return NewWithOptions(baseURL, Options{})
}

// NewWithOptions returns a remote client with the given options.
func NewWithOptions(baseURL string, opts Options) *Client {
	c := &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		plainHTTP:  &http.Client{},
		serverHTTP: &http.Client{},
	}
	if opts.InsecureTLS {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		// #nosec G402 -- an explicit per-server opt-in for a
		// self-signed certificate; external URLs keep verification.
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
		c.serverHTTP = &http.Client{Transport: tr}
	}
	return c
}

// SetToken replaces the bearer token (empty clears it).
func (c *Client) SetToken(token string) {
	c.mu.Lock()
	c.token = token
	c.mu.Unlock()
}

// Token returns the current bearer token.
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

func (c *Client) doHTTP(req *http.Request) (*http.Response, error) {
	if c.handler != nil {
		// Serialize in-process dispatch: a fresh recorder per call
		// keeps this trivially safe, and serializing avoids any
		// driver-level surprises under parallel poster fetches.
		c.roundTripMu.Lock()
		defer c.roundTripMu.Unlock()
		rec := httptest.NewRecorder()
		c.handler.ServeHTTP(rec, req)
		return rec.Result(), nil
	}
	return c.serverHTTP.Do(req)
}

func (c *Client) request(ctx context.Context, method, rawurl string, body any, auth bool) (*http.Response, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawurl, bodyReader)
	if err != nil {
		return nil, err
	}
	if auth {
		if token := c.Token(); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.doHTTP(req)
}

func (c *Client) urlFor(path string, query url.Values) string {
	raw := path
	if len(query) > 0 {
		raw += "?" + query.Encode()
	}
	if c.handler != nil {
		return "http://fyom.local" + raw
	}
	return c.baseURL + raw
}

// call performs a JSON request and decodes the envelope's data into out
// (out may be nil for 204-only endpoints).
func (c *Client) call(ctx context.Context, method, path string, query url.Values, body, out any) error {
	resp, err := c.request(ctx, method, c.urlFor(path, query), body, true)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	var env envelope
	if len(data) > 0 {
		if err := json.Unmarshal(data, &env); err != nil {
			return &APIError{Status: resp.StatusCode, Message: fmt.Sprintf("invalid response: %v", err)}
		}
	}
	if resp.StatusCode/100 != 2 {
		return &APIError{Status: resp.StatusCode, Code: env.ErrorCode, Message: env.Message}
	}
	if out != nil && len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("decode response data: %w", err)
		}
	}
	return nil
}
