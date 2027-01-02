package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// SystemStatus fetches GET /api/v1/system/status.
func (c *Client) SystemStatus(ctx context.Context) (*SystemStatus, error) {
	var out SystemStatus
	if err := c.call(ctx, http.MethodGet, "/api/v1/system/status", nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Login authenticates and stores the returned token on the client.
func (c *Client) Login(ctx context.Context, username, password string) (*LoginData, error) {
	var out LoginData
	body := map[string]string{"username": username, "password": password}
	if err := c.call(ctx, http.MethodPost, "/api/v1/auth/login", nil, body, &out); err != nil {
		return nil, err
	}
	c.SetToken(out.EffectiveToken())
	return &out, nil
}

// Register creates an account (first account becomes admin) and stores
// the returned session token if the backend issued one.
func (c *Client) Register(ctx context.Context, username, password string) (*LoginData, error) {
	var out LoginData
	body := map[string]string{"username": username, "password": password}
	if err := c.call(ctx, http.MethodPost, "/api/v1/auth/register", nil, body, &out); err != nil {
		return nil, err
	}
	c.SetToken(out.EffectiveToken())
	return &out, nil
}

// Me fetches the current user. Without a token it probes the guest
// session (401 with guest_disabled when guest browsing is off).
func (c *Client) Me(ctx context.Context) (*User, error) {
	var out User
	if err := c.call(ctx, http.MethodGet, "/api/v1/auth/me", nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Logout clears the client token. The backend has no logout endpoint;
// sessions are stateless JWTs.
func (c *Client) Logout() { c.SetToken("") }

// ChangePassword updates the current user's password.
func (c *Client) ChangePassword(ctx context.Context, oldPassword, newPassword string) error {
	body := map[string]string{"old_password": oldPassword, "new_password": newPassword}
	return c.call(ctx, http.MethodPut, "/api/v1/auth/me/password", nil, body, nil)
}

// UpdatePreferences sets the current user's preferred language and
// preferred audio languages (comma-separated ISO codes, "" clears).
func (c *Client) UpdatePreferences(ctx context.Context, language, audioLangs, subtitleLangs string) (*User, error) {
	var out struct {
		User
		Nested *User `json:"user"`
	}
	body := map[string]string{"preferred_language": language, "preferred_audio_langs": audioLangs, "preferred_subtitle_langs": subtitleLangs}
	if err := c.call(ctx, http.MethodPut, "/api/v1/auth/me/preferences", nil, body, &out); err != nil {
		return nil, err
	}
	if out.Nested != nil {
		return out.Nested, nil
	}
	if out.ID != "" {
		// Keep compatibility with servers that return the user directly.
		return &out.User, nil
	}
	return nil, fmt.Errorf("update preferences: missing user in response")
}

// OIDCConfig probes OIDC availability.
func (c *Client) OIDCConfig(ctx context.Context) (*OIDCConfig, error) {
	var out OIDCConfig
	if err := c.call(ctx, http.MethodGet, "/api/v1/auth/oidc/config", nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ExchangeOIDC redeems a one-time OIDC exchange code for a session.
func (c *Client) ExchangeOIDC(ctx context.Context, code string) (*LoginData, error) {
	var out LoginData
	body := map[string]string{"code": code}
	if err := c.call(ctx, http.MethodPost, "/api/v1/auth/oidc/exchange", nil, body, &out); err != nil {
		return nil, err
	}
	c.SetToken(out.EffectiveToken())
	return &out, nil
}

// NativeOIDCStart begins a native-app OIDC flow for a loopback
// redirect URI and returns the IdP authorize URL to open.
func (c *Client) NativeOIDCStart(ctx context.Context, redirectURI string) (*NativeOIDCStart, error) {
	var out NativeOIDCStart
	body := map[string]string{"redirect_uri": redirectURI}
	if err := c.call(ctx, http.MethodPost, "/api/v1/auth/oidc/native/start", nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// NativeOIDCExchange completes a native flow with the loopback
// delivered code and state, storing the session token.
func (c *Client) NativeOIDCExchange(ctx context.Context, code, state string) (*LoginData, error) {
	var out LoginData
	body := map[string]string{"code": code, "state": state}
	if err := c.call(ctx, http.MethodPost, "/api/v1/auth/oidc/native/finish", nil, body, &out); err != nil {
		return nil, err
	}
	c.SetToken(out.EffectiveToken())
	return &out, nil
}

func listQuery(p ListParams) url.Values {
	q := url.Values{}
	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	set("type", p.Type)
	set("q", p.Query)
	set("genre", p.Genre)
	set("library_id", p.LibraryID)
	set("status", p.Status)
	set("sort", p.Sort)
	if p.Page >= 1 {
		q.Set("page", strconv.Itoa(p.Page))
	}
	if p.PageSize >= 1 {
		q.Set("page_size", strconv.Itoa(p.PageSize))
	}
	return q
}

// ListMedia fetches a page of GET /api/v1/library.
func (c *Client) ListMedia(ctx context.Context, p ListParams) (*MediaList, error) {
	var out MediaList
	if err := c.call(ctx, http.MethodGet, "/api/v1/library", listQuery(p), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ActiveImportJobs fetches pending/running imports visible to this user.
func (c *Client) ActiveImportJobs(ctx context.Context) ([]ImportJob, error) {
	var out struct {
		Items []ImportJob `json:"items"`
	}
	if err := c.call(ctx, http.MethodGet, "/api/v1/library/import-jobs/active", nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// Genres fetches the genre facet list for the given filters.
func (c *Client) Genres(ctx context.Context, p ListParams) ([]string, error) {
	var out struct {
		Genres []string `json:"genres"`
	}
	if err := c.call(ctx, http.MethodGet, "/api/v1/library/genres", listQuery(p), nil, &out); err != nil {
		return nil, err
	}
	return out.Genres, nil
}

// ListByStatus fetches one page of GET /api/v1/library/by-status.
// Status uses the user's effective status (including derived show
// statuses), unlike ListMedia, which only returns catalog filters.
func (c *Client) ListByStatus(ctx context.Context, status string, page, pageSize int, libraryID string) (*MediaList, error) {
	q := url.Values{}
	q.Set("status", status)
	if page >= 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if pageSize >= 1 {
		q.Set("limit", strconv.Itoa(pageSize))
	}
	if libraryID != "" {
		q.Set("library_id", libraryID)
	}
	var out MediaList
	if err := c.call(ctx, http.MethodGet, "/api/v1/library/by-status", q, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ContinueWatching fetches GET /api/v1/library/continue (bare array payload).
// On this endpoint the JSON duration is the saved progress duration in
// seconds, shadowing the catalog runtime (minutes) every other
// endpoint returns in the same MediaItem.Duration field — callers
// must treat Duration as seconds here (and Position as seconds).
func (c *Client) ContinueWatching(ctx context.Context) ([]MediaItem, error) {
	return c.continueWatching(ctx, nil)
}

// ContinueWatchingForShow fetches unfinished progress for one show.
// The home strip stays on the default 20-item window; series Play uses
// this so an older in-progress episode is not hidden behind that cap.
func (c *Client) ContinueWatchingForShow(ctx context.Context, showID string) ([]MediaItem, error) {
	q := url.Values{}
	q.Set("show_id", showID)
	q.Set("limit", "100")
	return c.continueWatching(ctx, q)
}

func (c *Client) continueWatching(ctx context.Context, query url.Values) ([]MediaItem, error) {
	var out []MediaItem
	if err := c.call(ctx, http.MethodGet, "/api/v1/library/continue", query, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// MediaDetail fetches one item by id.
func (c *Client) MediaDetail(ctx context.Context, id string) (*MediaItem, error) {
	var out MediaItem
	path := "/api/v1/library/" + url.PathEscape(id)
	if err := c.call(ctx, http.MethodGet, path, nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Episodes fetches the episodes of a show.
func (c *Client) Episodes(ctx context.Context, showID string) ([]MediaItem, error) {
	var out []MediaItem
	path := "/api/v1/library/" + url.PathEscape(showID) + "/episodes"
	if err := c.call(ctx, http.MethodGet, path, nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Libraries fetches GET /api/v1/libraries (accessible libraries).
func (c *Client) Libraries(ctx context.Context) ([]Library, error) {
	var out []Library
	if err := c.call(ctx, http.MethodGet, "/api/v1/libraries", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SetStatus sets the user status for an item.
func (c *Client) SetStatus(ctx context.Context, id, status string) error {
	body := map[string]string{"status": status}
	path := "/api/v1/media/" + url.PathEscape(id) + "/status"
	return c.call(ctx, http.MethodPut, path, nil, body, nil)
}

// GetProgress fetches watch progress (zero value when none recorded).
func (c *Client) GetProgress(ctx context.Context, id string) (*Progress, error) {
	var out Progress
	path := "/api/v1/media/" + url.PathEscape(id) + "/progress"
	if err := c.call(ctx, http.MethodGet, path, nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetProgress writes watch progress.
func (c *Client) SetProgress(ctx context.Context, id string, p Progress) error {
	body := map[string]any{"position": p.Position, "duration": p.Duration, "finished": p.Finished}
	path := "/api/v1/media/" + url.PathEscape(id) + "/progress"
	return c.call(ctx, http.MethodPut, path, nil, body, nil)
}

// ExternalPlayers lists detected external players (desktop runtime only).
func (c *Client) ExternalPlayers(ctx context.Context) ([]ExternalPlayer, error) {
	var out struct {
		Players []ExternalPlayer `json:"players"`
	}
	if err := c.call(ctx, http.MethodGet, "/api/v1/media/external-players", nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Players, nil
}

// ExternalPlay launches an external player for an item (desktop only).
// The resolved filesystem path never leaves the Go process.
func (c *Client) ExternalPlay(ctx context.Context, id, player string) (*ExternalPlayResult, error) {
	var out ExternalPlayResult
	path := "/api/v1/media/" + url.PathEscape(id) + "/external-play"
	if err := c.call(ctx, http.MethodPost, path, nil, ExternalPlayRequest{Player: player}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FetchBytes downloads a resource URL returned by the API. Relative
// presigned paths are fetched through the in-process transport;
// absolute URLs (S3 presigned) go over real HTTP without the JWT
// header. And must return bytes without allocating more than needed.
func (c *Client) FetchBytes(ctx context.Context, rawurl string) ([]byte, error) {
	if rawurl == "" {
		return nil, fmt.Errorf("empty url")
	}
	var resp *http.Response
	var err error
	isAbsolute := strings.HasPrefix(rawurl, "http://") || strings.HasPrefix(rawurl, "https://")
	isLocal := c.handler != nil && strings.Contains(rawurl, "://fyom.local")
	switch {
	case isLocal:
		resp, err = c.request(ctx, http.MethodGet, rawurl, nil, false)
	case isAbsolute:
		// Remote presigned URL (e.g. S3): real HTTP, never the JWT.
		// Same-origin URLs follow the server's TLS policy; other hosts
		// keep the default verification.
		var req *http.Request
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
		if err == nil {
			hc := c.plainHTTP
			if sameOriginURL(c.baseURL, rawurl) {
				hc = c.serverHTTP
			}
			resp, err = hc.Do(req)
		}
	default:
		path := rawurl
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		resp, err = c.request(ctx, http.MethodGet, c.urlFor(path, nil), nil, false)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return nil, &APIError{Status: resp.StatusCode, Message: "fetch failed"}
	}
	return io.ReadAll(resp.Body)
}
