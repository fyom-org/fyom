package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Subtitle is one external subtitle sidecar listed by the server.
type Subtitle struct {
	Index           int    `json:"index"`
	FileName        string `json:"file_name"`
	Language        string `json:"language,omitempty"`
	Title           string `json:"title,omitempty"`
	Format          string `json:"format,omitempty"`
	Default         bool   `json:"default,omitempty"`
	Forced          bool   `json:"forced,omitempty"`
	HearingImpaired bool   `json:"hearing_impaired,omitempty"`
}

// ListSubtitles fetches the external subtitles recognized for an item.
//
// The returned indexes address GET /api/v1/media/{id}/subtitles/{index},
// which is authorized by the bearer token, so callers that hand the URL
// to another process must forward the token.
func (c *Client) ListSubtitles(ctx context.Context, id string) ([]Subtitle, error) {
	var out struct {
		Subtitles []Subtitle `json:"subtitles"`
	}
	path := "/api/v1/media/" + url.PathEscape(id) + "/subtitles"
	if err := c.call(ctx, http.MethodGet, path, nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Subtitles, nil
}

// SubtitleURL is the absolute URL of an external subtitle sidecar.
func (c *Client) SubtitleURL(id string, index int) string {
	return c.AbsoluteURL(fmt.Sprintf("/api/v1/media/%s/subtitles/%d", url.PathEscape(id), index))
}

// DownloadSubtitle writes an authenticated external subtitle sidecar to dst.
func (c *Client) DownloadSubtitle(ctx context.Context, id string, index int, dst io.Writer) error {
	resp, err := c.request(ctx, http.MethodGet, c.SubtitleURL(id, index), nil, true)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return &APIError{Status: resp.StatusCode, Message: "subtitle download failed"}
	}
	_, err = io.Copy(dst, resp.Body)
	return err
}

// AbsoluteURL makes a server-relative URL absolute against the server
// base URL. Absolute URLs are returned unchanged.
//
// A server answers with relative presigned URLs (streams, posters,
// subtitles); a process that consumes them outside the client's HTTP
// transport — libmpv, for one — needs the base prefixed.
func (c *Client) AbsoluteURL(raw string) string {
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	if c.handler != nil {
		// In-process mode has no address; callers that need a URL
		// outside the process cannot use one.
		return "http://fyom.local" + raw
	}
	return strings.TrimRight(c.baseURL, "/") + raw
}

// BaseURL returns the remote server address ("" for in-process mode).
func (c *Client) BaseURL() string {
	if c.handler != nil {
		return ""
	}
	return c.baseURL
}

// sameOriginURL reports whether raw is an absolute URL on the configured
// server's scheme and host.
func sameOriginURL(base, raw string) bool {
	baseURL, err := url.Parse(base)
	if err != nil {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return false
	}
	return strings.EqualFold(baseURL.Scheme, u.Scheme) && strings.EqualFold(baseURL.Host, u.Host)
}
