package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// AdminUser mirrors the admin user-management payload. It intentionally
// has no password field; OIDC is reported as a boolean only.
type AdminUser struct {
	ID                string `json:"id"`
	Username          string `json:"username"`
	Role              string `json:"role"`
	Disabled          bool   `json:"disabled"`
	PreferredLanguage string `json:"preferred_language"`
	OIDC              bool   `json:"oidc"`
	Current           bool   `json:"current"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

// AdminUserCreate is the create-user request body.
type AdminUserCreate struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// AdminUserUpdate is the role/disabled request body.
type AdminUserUpdate struct {
	Role     string `json:"role"`
	Disabled bool   `json:"disabled"`
}

// AdminUsers fetches GET /api/v1/admin/users.
func (c *Client) AdminUsers(ctx context.Context) ([]AdminUser, error) {
	var out []AdminUser
	if err := c.call(ctx, http.MethodGet, "/api/v1/admin/users", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// AdminCreateUser creates a local user.
func (c *Client) AdminCreateUser(ctx context.Context, in AdminUserCreate) (*AdminUser, error) {
	var out AdminUser
	if err := c.call(ctx, http.MethodPost, "/api/v1/admin/users", nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminUpdateUser changes a user's role or disabled state.
func (c *Client) AdminUpdateUser(ctx context.Context, id string, in AdminUserUpdate) (*AdminUser, error) {
	var out AdminUser
	path := "/api/v1/admin/users/" + url.PathEscape(id)
	if err := c.call(ctx, http.MethodPut, path, nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminResetUserPassword resets a local user's password.
func (c *Client) AdminResetUserPassword(ctx context.Context, id, password string) error {
	path := "/api/v1/admin/users/" + url.PathEscape(id) + "/password"
	return c.call(ctx, http.MethodPut, path, nil, map[string]string{"password": password}, nil)
}

// AdminDeleteUser permanently deletes a user and their per-user state.
func (c *Client) AdminDeleteUser(ctx context.Context, id string) error {
	path := "/api/v1/admin/users/" + url.PathEscape(id)
	return c.call(ctx, http.MethodDelete, path, nil, nil, nil)
}

// AdminStats mirrors repository.AdminStats.
type AdminStats struct {
	Library struct {
		TotalItems int `json:"total_items"`
		Movies     int `json:"movies"`
		Shows      int `json:"shows"`
		Episodes   int `json:"episodes"`
	} `json:"library"`
	Providers struct {
		Total   int      `json:"total"`
		Enabled int      `json:"enabled"`
		Types   []string `json:"types"`
	} `json:"providers"`
	Users struct {
		Total  int `json:"total"`
		Admins int `json:"admins"`
	} `json:"users"`
	Storage map[string]int `json:"storage"`
	Imports struct {
		Total   int `json:"total"`
		Running int `json:"running"`
		Done    int `json:"done"`
		Error   int `json:"error"`
	} `json:"imports"`
}

// ImportJob mirrors model.ImportJob.
type ImportJob struct {
	ID            string `json:"id"`
	SourcePath    string `json:"source_path"`
	Status        string `json:"status"`
	TotalItems    int    `json:"total_items"`
	DoneItems     int    `json:"done_items"`
	Stage         string `json:"stage"`
	Progress      int    `json:"progress"`
	LibraryID     string `json:"library_id"`
	ErrorMsg      string `json:"error_msg,omitempty"`
	ScannedFiles  int    `json:"scanned_files"`
	ImportedItems int    `json:"imported_items"`
	UpdatedItems  int    `json:"updated_items"`
	SkippedFiles  int    `json:"skipped_files"`
	DurationMS    int64  `json:"duration_ms"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

// Terminal reports whether the job reached a final state.
func (j *ImportJob) Terminal() bool {
	if j == nil {
		return true
	}
	switch j.Status {
	case "done", "completed", "failed", "error":
		return true
	}
	return false
}

// ImportJobList mirrors GET /admin/import-jobs.
type ImportJobList struct {
	Items []ImportJob `json:"items"`
	Total int         `json:"total"`
	Page  int         `json:"page"`
	Limit int         `json:"limit"`
}

// AdminMediaItem mirrors model.MediaItem as returned by the admin
// media/missing endpoints (no presigned URLs; genres etc. stay raw).
type AdminMediaItem struct {
	ID         string  `json:"id"`
	Type       string  `json:"type"`
	Title      string  `json:"title"`
	SortTitle  string  `json:"sort_title,omitempty"`
	Year       int     `json:"year,omitempty"`
	Overview   string  `json:"overview,omitempty"`
	Rating     float64 `json:"rating,omitempty"`
	Duration   int     `json:"duration,omitempty"`
	ParentID   string  `json:"parent_id,omitempty"`
	Season     *int    `json:"season,omitempty"`
	Episode    *int    `json:"episode,omitempty"`
	ProviderID string  `json:"provider_id"`
	LibraryID  string  `json:"library_id"`
	Status     string  `json:"status"`
	CreatedAt  string  `json:"created_at"`

	EpisodeCount int              `json:"episode_count"`
	Episodes     []AdminMediaItem `json:"episodes"`
	ParentTitle  string           `json:"parent_title,omitempty"`
}

// AdminMediaList mirrors GET /admin/media.
type AdminMediaList struct {
	Items      []AdminMediaItem `json:"items"`
	Total      int              `json:"total"`
	Page       int              `json:"page"`
	Limit      int              `json:"limit"`
	TotalPages int              `json:"total_pages"`
}

// AdminMediaParams carries GET /admin/media filters.
type AdminMediaParams struct {
	Query     string
	Type      string
	LibraryID string
	Sort      string
	Page      int
	Limit     int
}

// MissingList mirrors GET /admin/media/missing.
type MissingList struct {
	Items []AdminMediaItem `json:"items"`
	Total int              `json:"total"`
	Page  int              `json:"page"`
	Limit int              `json:"limit"`
}

// PermissionEntry mirrors repository.UserLibraryPermission.
type PermissionEntry struct {
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	Role        string `json:"role,omitempty"`
	LibraryID   string `json:"library_id"`
	LibraryName string `json:"library_name"`
	CanView     bool   `json:"can_view"`
}

// PermissionUpdate is one grant/revoke in a batch update.
type PermissionUpdate struct {
	UserID    string `json:"user_id"`
	LibraryID string `json:"library_id"`
	CanView   bool   `json:"can_view"`
}

// AdminLibrary mirrors handler.libraryWithCounts.
type AdminLibrary struct {
	Library
	MissingCount int `json:"missing_count"`
}

// LibraryInput is the create payload for POST /admin/libraries.
type LibraryInput struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	ProviderID     string `json:"provider_id"`
	SourcePath     string `json:"source_path"`
	MetadataSource string `json:"metadata_source"`
}

// Provider mirrors handler.providerResponse (secret already redacted).
type Provider struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	DisplayName  string `json:"display_name"`
	Config       string `json:"config"`
	Enabled      bool   `json:"enabled"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
	ConfigValid  bool   `json:"config_valid"`
	ConfigError  string `json:"config_error,omitempty"`
	ItemCount    int    `json:"item_count"`
	LibraryCount int    `json:"library_count"`
}

// AdminStats fetches GET /api/v1/admin/stats.
func (c *Client) AdminStats(ctx context.Context) (*AdminStats, error) {
	var out AdminStats
	if err := c.call(ctx, http.MethodGet, "/api/v1/admin/stats", nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminImportJobs fetches one page of GET /api/v1/admin/import-jobs.
func (c *Client) AdminImportJobs(ctx context.Context, page, limit int) (*ImportJobList, error) {
	q := url.Values{}
	if page >= 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if limit >= 1 {
		q.Set("limit", strconv.Itoa(limit))
	}
	var out ImportJobList
	if err := c.call(ctx, http.MethodGet, "/api/v1/admin/import-jobs", q, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminSettings fetches all settings as a flat string map
// (oidc_client_secret is write-only and reported as configured flag).
func (c *Client) AdminSettings(ctx context.Context) (map[string]string, error) {
	var out map[string]string
	if err := c.call(ctx, http.MethodGet, "/api/v1/admin/settings", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateAdminSettings writes settings (existing keys only, plus
// library_refresh_interval_* and the OIDC keys).
func (c *Client) UpdateAdminSettings(ctx context.Context, values map[string]string) error {
	return c.call(ctx, http.MethodPut, "/api/v1/admin/settings", nil, values, nil)
}

// AdminMedia fetches GET /api/v1/admin/media.
func (c *Client) AdminMedia(ctx context.Context, p AdminMediaParams) (*AdminMediaList, error) {
	q := url.Values{}
	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	set("q", p.Query)
	set("type", p.Type)
	set("library_id", p.LibraryID)
	set("sort", p.Sort)
	if p.Page >= 1 {
		q.Set("page", strconv.Itoa(p.Page))
	}
	if p.Limit >= 1 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	var out AdminMediaList
	if err := c.call(ctx, http.MethodGet, "/api/v1/admin/media", q, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminDeleteMedia deletes one catalog item.
func (c *Client) AdminDeleteMedia(ctx context.Context, id string) error {
	path := "/api/v1/admin/media/" + url.PathEscape(id)
	return c.call(ctx, http.MethodDelete, path, nil, nil, nil)
}

// AdminMissing fetches one page of missing items.
func (c *Client) AdminMissing(ctx context.Context, page, limit int, libraryID string) (*MissingList, error) {
	q := url.Values{}
	if libraryID != "" {
		q.Set("library_id", libraryID)
	}
	if page >= 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if limit >= 1 {
		q.Set("limit", strconv.Itoa(limit))
	}
	var out MissingList
	if err := c.call(ctx, http.MethodGet, "/api/v1/admin/media/missing", q, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminDeleteMissing deletes every missing item (optionally scoped to
// one library when libraryID is non-empty).
func (c *Client) AdminDeleteMissing(ctx context.Context, libraryID string) error {
	body := map[string]string{"library_id": libraryID}
	return c.call(ctx, http.MethodDelete, "/api/v1/admin/media/missing", nil, body, nil)
}

// AdminLibraries fetches GET /api/v1/admin/libraries (with counts).
func (c *Client) AdminLibraries(ctx context.Context) ([]AdminLibrary, error) {
	var out []AdminLibrary
	if err := c.call(ctx, http.MethodGet, "/api/v1/admin/libraries", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// AdminCreateLibrary creates a library.
func (c *Client) AdminCreateLibrary(ctx context.Context, in LibraryInput) (*AdminLibrary, error) {
	var out AdminLibrary
	if err := c.call(ctx, http.MethodPost, "/api/v1/admin/libraries", nil, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminUpdateLibrary partially updates a library; only non-nil fields
// in fields are sent (keys: name, type, provider_id, source_path,
// metadata_source).
func (c *Client) AdminUpdateLibrary(ctx context.Context, id string, fields map[string]string) (*AdminLibrary, error) {
	var out AdminLibrary
	path := "/api/v1/admin/libraries/" + url.PathEscape(id)
	if err := c.call(ctx, http.MethodPut, path, nil, fields, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminDeleteLibrary deletes an empty library (409 when it still has items).
func (c *Client) AdminDeleteLibrary(ctx context.Context, id string) error {
	path := "/api/v1/admin/libraries/" + url.PathEscape(id)
	return c.call(ctx, http.MethodDelete, path, nil, nil, nil)
}

// AdminDeleteLibraryItems deletes a library together with its items.
func (c *Client) AdminDeleteLibraryItems(ctx context.Context, id string) error {
	q := url.Values{"mode": {"cascade"}}
	path := "/api/v1/admin/libraries/" + url.PathEscape(id) + "/items"
	return c.call(ctx, http.MethodDelete, path, q, nil, nil)
}

// AdminCheckMissing runs the missing-file check for a library.
func (c *Client) AdminCheckMissing(ctx context.Context, id string) (int, error) {
	var out struct {
		Missing int `json:"missing"`
	}
	path := "/api/v1/admin/libraries/" + url.PathEscape(id) + "/check-missing"
	if err := c.call(ctx, http.MethodPost, path, nil, nil, &out); err != nil {
		return 0, err
	}
	return out.Missing, nil
}

// TriggerImport starts an import job via POST /api/v1/library/import.
func (c *Client) TriggerImport(ctx context.Context, sourcePath, providerID, libraryID string) (*ImportResponse, error) {
	var out ImportResponse
	body := map[string]string{
		"source_path": sourcePath, "provider_id": providerID, "library_id": libraryID,
	}
	if err := c.call(ctx, http.MethodPost, "/api/v1/library/import", nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ImportResponse mirrors the import-trigger payload.
type ImportResponse struct {
	JobID  string `json:"job_id"`
	Status string `json:"status"`
}

// GetJob fetches one import job's status.
func (c *Client) GetJob(ctx context.Context, jobID string) (*ImportJob, error) {
	var out ImportJob
	path := "/api/v1/library/jobs/" + url.PathEscape(jobID)
	if err := c.call(ctx, http.MethodGet, path, nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminProviders fetches GET /api/v1/admin/providers.
func (c *Client) AdminProviders(ctx context.Context) ([]Provider, error) {
	var out []Provider
	if err := c.call(ctx, http.MethodGet, "/api/v1/admin/providers", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// AdminCreateProvider creates a provider. config is sent as a nested
// JSON object value.
func (c *Client) AdminCreateProvider(ctx context.Context, id, typ, displayName string, config map[string]any, enabled bool) (*Provider, error) {
	var out Provider
	body := map[string]any{
		"id": id, "type": typ, "display_name": displayName,
		"config": config, "enabled": enabled,
	}
	if err := c.call(ctx, http.MethodPost, "/api/v1/admin/providers", nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminUpdateProvider partially updates a provider; nil fields are omitted.
func (c *Client) AdminUpdateProvider(ctx context.Context, id string, displayName *string, config map[string]any, enabled *bool) (*Provider, error) {
	var out Provider
	body := map[string]any{}
	if displayName != nil {
		body["display_name"] = *displayName
	}
	if config != nil {
		body["config"] = config
	}
	if enabled != nil {
		body["enabled"] = *enabled
	}
	path := "/api/v1/admin/providers/" + url.PathEscape(id)
	if err := c.call(ctx, http.MethodPut, path, nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminDeleteProvider deletes a provider.
func (c *Client) AdminDeleteProvider(ctx context.Context, id string) error {
	path := "/api/v1/admin/providers/" + url.PathEscape(id)
	return c.call(ctx, http.MethodDelete, path, nil, nil, nil)
}

// AdminPermissions fetches the full user×library permission matrix rows.
func (c *Client) AdminPermissions(ctx context.Context) ([]PermissionEntry, error) {
	var out []PermissionEntry
	if err := c.call(ctx, http.MethodGet, "/api/v1/admin/permissions", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// AdminSetPermission sets one matrix cell.
func (c *Client) AdminSetPermission(ctx context.Context, userID, libraryID string, canView bool) error {
	body := map[string]any{"user_id": userID, "library_id": libraryID, "can_view": canView}
	return c.call(ctx, http.MethodPut, "/api/v1/admin/permissions", nil, body, nil)
}

// AdminSetPermissionsBatch applies many cell updates atomically.
func (c *Client) AdminSetPermissionsBatch(ctx context.Context, updates []PermissionUpdate) error {
	body := map[string]any{"updates": updates}
	return c.call(ctx, http.MethodPut, "/api/v1/admin/permissions/batch", nil, body, nil)
}

// AdminRepair runs the legacy repair endpoint (dry-run unless apply).
func (c *Client) AdminRepair(ctx context.Context, dryRun bool) (json.RawMessage, error) {
	var out json.RawMessage
	body := map[string]any{"dry_run": dryRun}
	if err := c.call(ctx, http.MethodPost, "/api/v1/admin/repair", nil, body, &out); err != nil {
		return nil, fmt.Errorf("repair: %w", err)
	}
	return out, nil
}
