package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/pkg/errors"
	"github.com/fyom/fyom/pkg/response"
)

// AdminHandler handles admin-only system endpoints.
type AdminHandler struct {
	repo        *repository.AdminRepository
	mediaRepo   *repository.MediaRepository
	settingRepo *repository.SystemSettingRepository
	libPermRepo *repository.LibraryPermissionRepository
	userRepo    *repository.UserRepository
	db          *repository.DB
}

// NewAdminHandler creates a new AdminHandler.
func NewAdminHandler(repo *repository.AdminRepository, mediaRepo *repository.MediaRepository, settingRepo *repository.SystemSettingRepository, libPermRepo *repository.LibraryPermissionRepository, userRepo *repository.UserRepository, db *repository.DB) *AdminHandler {
	return &AdminHandler{repo: repo, mediaRepo: mediaRepo, settingRepo: settingRepo, libPermRepo: libPermRepo, userRepo: userRepo, db: db}
}

// GetStats returns aggregate system statistics.
func (h *AdminHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.repo.GetStats(r.Context())
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	response.Success(w, stats)
}

// ListImportJobs returns a paginated list of import jobs.
func (h *AdminHandler) ListImportJobs(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}

	jobs, total, err := h.repo.ListJobs(r.Context(), page, limit)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	if jobs == nil {
		jobs = []model.ImportJob{}
	}

	response.Success(w, map[string]interface{}{
		"items": jobs,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// GetSettings returns all system settings as a flat object.
func (h *AdminHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	rows, err := h.settingRepo.List(r.Context())
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	result := make(map[string]string)
	for _, row := range rows {
		result[row.Key] = row.Value
	}
	// The OIDC client secret is write-only: never return it to the
	// browser, only report whether one is configured.
	result["oidc_client_secret_configured"] = strconv.FormatBool(result["oidc_client_secret"] != "")
	delete(result, "oidc_client_secret")
	if h.userRepo != nil {
		if guest, err := h.userRepo.GetGuest(r.Context()); err == nil && guest != nil {
			result["guest_enabled"] = strconv.FormatBool(!guest.Disabled)
		}
	}
	response.Success(w, result)
}

// UpdateSettings updates system settings. Only existing keys are allowed.
func (h *AdminHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeInvalidJSON, "")
		return
	}

	existing, err := h.settingRepo.List(r.Context())
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	allowed := make(map[string]bool)
	for _, row := range existing {
		allowed[row.Key] = true
	}

	for key, value := range body {
		if oidcSettingKeys[key] {
			if reason := validateOIDCSetting(key, value); reason != "" {
				response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, "invalid "+key+": "+reason)
				return
			}
		}
		if key == "guest_enabled" && value != "true" && value != "false" {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, "invalid guest_enabled: must be true or false")
			return
		}
	}

	for key, value := range body {
		if !allowed[key] && !strings.HasPrefix(key, "library_refresh_interval_") && !oidcSettingKeys[key] && key != "guest_enabled" {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeUnknownSetting, "unknown setting: "+key)
			return
		}
		if key == "guest_enabled" {
			if h.userRepo != nil {
				if guest, err := h.userRepo.GetGuest(r.Context()); err == nil && guest != nil {
					if err := h.userRepo.SetDisabled(r.Context(), guest.ID, value != "true"); err != nil {
						response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
						return
					}
				}
			}
			continue
		}
		if key == "oidc_client_secret" && value == "" {
			continue
		}
		if err := h.settingRepo.SetSetting(r.Context(), key, value); err != nil {
			response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
			return
		}
	}
	response.NoContent(w)
}

// oidcSettingKeys are the system_settings keys the admin panel may
// manage for OIDC login. The client secret is stored here but is
// write-only over the API (see GetSettings).
var oidcSettingKeys = map[string]bool{
	"oidc_enabled":                true,
	"oidc_issuer":                 true,
	"oidc_client_id":              true,
	"oidc_client_secret":          true,
	"oidc_redirect_uri":           true,
	"oidc_scopes":                 true,
	"oidc_display_name":           true,
	"oidc_auto_register":          true,
	"oidc_link_by_verified_email": true,
	"oidc_username_claim":         true,
	"oidc_admin_claim":            true,
	"oidc_admin_values":           true,
}

// validateOIDCSetting returns a rejection reason, or "" when valid.
func validateOIDCSetting(key, value string) string {
	switch key {
	case "oidc_enabled", "oidc_auto_register", "oidc_link_by_verified_email":
		if value != "true" && value != "false" {
			return "must be true or false"
		}
	case "oidc_issuer", "oidc_redirect_uri":
		if value != "" {
			u, err := url.Parse(value)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return "must be an http(s) URL"
			}
		}
	case "oidc_scopes", "oidc_admin_values":
		if value != "" {
			var arr []string
			if err := json.Unmarshal([]byte(value), &arr); err != nil {
				return "must be a JSON array of strings"
			}
		}
	}
	return ""
}

// ListMedia returns a paginated, searchable list of all media items (admin).
func (h *AdminHandler) ListMedia(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	q := r.URL.Query().Get("q")
	mediaType := r.URL.Query().Get("type")
	libraryID := r.URL.Query().Get("library_id")
	sort := r.URL.Query().Get("sort")
	if sort == "" {
		sort = "created_desc"
	}

	var whereClauses []string
	var whereArgs []interface{}

	if q != "" {
		pattern := "%" + q + "%"
		whereClauses = append(whereClauses, "(title LIKE ? OR sort_title LIKE ?)")
		whereArgs = append(whereArgs, pattern, pattern)
	}
	if mediaType != "" {
		whereClauses = append(whereClauses, "type = ?")
		whereArgs = append(whereArgs, mediaType)
	}
	if libraryID != "" {
		whereClauses = append(whereClauses, "library_id = ?")
		whereArgs = append(whereArgs, libraryID)
	}

	var where string
	if len(whereClauses) > 0 {
		where = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	orderBy := "created_at DESC"
	switch sort {
	case "title_asc":
		orderBy = "title ASC"
	case "title_desc":
		orderBy = "title DESC"
	case "created_asc":
		orderBy = "created_at ASC"
	}

	var total int
	countQuery := "SELECT COUNT(*) FROM media_items" + where
	if err := h.db.QueryRowContext(r.Context(), countQuery, whereArgs...).Scan(&total); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	offset := (page - 1) * limit
	dataQuery := "SELECT " + repository.MediaColumns + " FROM media_items" + where + " ORDER BY " + orderBy + " LIMIT ? OFFSET ?"
	dataArgs := append(whereArgs, limit, offset)

	rows, err := h.db.QueryContext(r.Context(), dataQuery, dataArgs...)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("failed to close rows", "error", cerr)
		}
	}()

	items, err := repository.ScanMediaItemRows(rows)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	response.Success(w, map[string]interface{}{
		"items": items,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// DeleteMedia deletes a single media item. Shows cascade to episodes.
func (h *AdminHandler) DeleteMedia(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeMissingID, "")
		return
	}

	item, err := h.mediaRepo.Get(r.Context(), id)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	if item == nil {
		response.ErrorCode(w, http.StatusNotFound, errors.CodeNotFound, "")
		return
	}

	if item.Type == "show" {
		if err := h.mediaRepo.DeleteShowWithEpisodes(r.Context(), id); err != nil {
			response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
			return
		}
	} else {
		if err := h.mediaRepo.Delete(r.Context(), id); err != nil {
			response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
			return
		}
	}
	response.NoContent(w)
}

// ListPermissions returns all library permissions (admin only).
func (h *AdminHandler) ListPermissions(w http.ResponseWriter, r *http.Request) {
	perms, err := h.libPermRepo.GetAllPermissions(r.Context())
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	if perms == nil {
		perms = []repository.UserLibraryPermission{}
	}
	response.Success(w, perms)
}

// UpdatePermission sets a single library permission (admin only).
func (h *AdminHandler) UpdatePermission(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID    string `json:"user_id"`
		LibraryID string `json:"library_id"`
		CanView   bool   `json:"can_view"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeInvalidJSON, "")
		return
	}
	if req.UserID == "" || req.LibraryID == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeUserIDAndLibraryIDRequired, "")
		return
	}

	if err := h.libPermRepo.SetPermission(r.Context(), req.UserID, req.LibraryID, req.CanView); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	response.NoContent(w)
}

// UpdatePermissionsBatch applies multiple grant/revoke updates atomically
// (admin only). Used by bulk actions such as "grant all libraries".
func (h *AdminHandler) UpdatePermissionsBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Updates []repository.PermissionUpdate `json:"updates"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeInvalidJSON, "")
		return
	}
	if len(req.Updates) == 0 || len(req.Updates) > 1000 {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeBadRequest, "")
		return
	}
	for _, update := range req.Updates {
		if update.UserID == "" || update.LibraryID == "" {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeUserIDAndLibraryIDRequired, "")
			return
		}
	}

	if err := h.libPermRepo.SetPermissions(r.Context(), req.Updates); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	response.NoContent(w)
}

// ListMissing returns paginated missing items (admin only).
func (h *AdminHandler) ListMissing(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	libraryID := r.URL.Query().Get("library_id")
	query := "SELECT " + repository.MediaColumns + " FROM media_items WHERE status = 'missing'"
	var args []interface{}
	if libraryID != "" {
		query += " AND library_id = ?"
		args = append(args, libraryID)
	}
	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, limit, (page-1)*limit)

	rows, err := h.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("failed to close rows", "error", cerr)
		}
	}()

	items, err := repository.ScanMediaItemRows(rows)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	var total int
	countQuery := "SELECT COUNT(*) FROM media_items WHERE status = 'missing'"
	var countArgs []interface{}
	if libraryID != "" {
		countQuery += " AND library_id = ?"
		countArgs = append(countArgs, libraryID)
	}
	if err := h.db.QueryRowContext(r.Context(), countQuery, countArgs...).Scan(&total); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	response.Success(w, map[string]interface{}{
		"items": items,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// DeleteMissing deletes all missing items (admin only).
func (h *AdminHandler) DeleteMissing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LibraryID string `json:"library_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	defer func() { _ = tx.Rollback() }()

	// Get IDs of missing items to delete.
	query := "SELECT id FROM media_items WHERE status = 'missing'"
	var args []interface{}
	if req.LibraryID != "" {
		query += " AND library_id = ?"
		args = append(args, req.LibraryID)
	}
	rows, err := tx.QueryContext(r.Context(), query, args...)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("rows.Close failed", "error", cerr)
		}
	}()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
			return
		}
		ids = append(ids, id)
	}

	if len(ids) == 0 {
		response.Success(w, map[string]interface{}{"deleted_count": 0})
		return
	}

	// Delete watch progress for these items.
	placeholders := make([]string, len(ids))
	idArgs := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		idArgs[i] = id
	}
	if _, err := tx.ExecContext(r.Context(), "DELETE FROM watch_progress WHERE media_item_id IN ("+strings.Join(placeholders, ",")+")", idArgs...); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	// Delete episodes whose parent is in the list.
	if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_items WHERE parent_id IN ("+strings.Join(placeholders, ",")+")", idArgs...); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	// Delete the items themselves.
	if _, err := tx.ExecContext(r.Context(), "DELETE FROM media_items WHERE id IN ("+strings.Join(placeholders, ",")+")", idArgs...); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	if err := tx.Commit(); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	response.Success(w, map[string]interface{}{"deleted_count": len(ids)})
}
