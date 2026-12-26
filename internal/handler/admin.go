package handler

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/fyom-org/fyom/pkg/errors"
	"github.com/fyom-org/fyom/pkg/response"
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

// ClearFinishedImportJobs deletes terminal history without interrupting or
// deleting pending/running imports.
func (h *AdminHandler) ClearFinishedImportJobs(w http.ResponseWriter, r *http.Request) {
	deleted, err := h.repo.DeleteFinishedJobs(r.Context())
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	response.Success(w, map[string]int64{"deleted": deleted})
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

// adminMediaItem is the ListMedia wire shape: the flat media item plus,
// for shows, the episodes attached server-side so the paginated page
// never splits a show from its episodes. parent_title is set for
// episodes so flat (episode-filter) listings can name their show.
type adminMediaItem struct {
	model.MediaItem
	EpisodeCount int               `json:"episode_count"`
	Episodes     []model.MediaItem `json:"episodes"`
	ParentTitle  string            `json:"parent_title,omitempty"`
}

// escapeLikePattern escapes a literal search string for use inside a
// LIKE pattern with ESCAPE '\', so user-typed %/_ match literally
// instead of acting as wildcards.
func escapeLikePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func adminTitleMatches(item model.MediaItem, qLower string) bool {
	return strings.Contains(strings.ToLower(item.Title), qLower) ||
		strings.Contains(strings.ToLower(item.SortTitle), qLower)
}

// ListMedia returns a paginated, searchable list of media items (admin).
//
// Pagination is group-aware except in episode mode: a page holds up to
// limit roots (movies, shows, and orphan episodes whose parent show is
// missing), and each show carries its episodes nested in `episodes`.
// Episode mode (type=episode) paginates episodes flat. `total` counts
// the paginated units (roots, or episodes in episode mode), so
// total_pages = ceil(total/limit) always matches the page count.
func (h *AdminHandler) ListMedia(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	page := 1
	if raw := query.Get("page"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeBadRequest, "")
			return
		}
		page = v
	}
	limit := 20
	if raw := query.Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeBadRequest, "")
			return
		}
		limit = min(v, 100)
	}

	q := strings.TrimSpace(query.Get("q"))
	mediaType := query.Get("type")
	switch mediaType {
	case "", "movie", "show", "episode":
	default:
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeTypeInvalid, "")
		return
	}
	libraryID := query.Get("library_id")

	// Every ordering ends in id ASC so equal timestamps/titles cannot
	// shift rows between pages. Both created_desc and the legacy
	// created_at_desc spelling are accepted.
	sort := query.Get("sort")
	if sort == "" {
		sort = "created_desc"
	}
	orderBy, ok := map[string]string{
		"created_desc":    "created_at DESC, id ASC",
		"created_at_desc": "created_at DESC, id ASC",
		"created_asc":     "created_at ASC, id ASC",
		"created_at_asc":  "created_at ASC, id ASC",
		"title_asc":       "COALESCE(NULLIF(sort_title, ''), title) COLLATE NOCASE ASC, id ASC",
		"title_desc":      "COALESCE(NULLIF(sort_title, ''), title) COLLATE NOCASE DESC, id ASC",
	}[sort]
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeBadRequest, "")
		return
	}

	grouped := mediaType != "episode"

	// buildWhere assembles the root-row predicate. Admin search treats a
	// show as a match when one of its episodes matches; the whole OR must
	// stay parenthesized because the other filters are ANDed with it.
	buildWhere := func(useFTS bool) (string, []any) {
		var whereClauses []string
		var whereArgs []any

		if grouped {
			// Roots only: episodes with an existing parent show ride along
			// nested under that show instead of consuming page slots.
			whereClauses = append(whereClauses, "(type IN ('movie', 'show') OR NOT EXISTS (SELECT 1 FROM media_items p WHERE p.id = media_items.parent_id AND p.type = 'show'))")
		}
		if q != "" {
			pattern := "%" + escapeLikePattern(q) + "%"
			clause, args := repository.MediaTitleSearchPredicate("media_items", q, pattern, true, useFTS)
			if grouped && mediaType != "movie" {
				episodeClause, episodeArgs := repository.MediaTitleSearchPredicate("ep", q, pattern, true, useFTS)
				clause += " OR EXISTS (SELECT 1 FROM media_items ep WHERE ep.parent_id = media_items.id AND ep.type = 'episode' AND " + episodeClause
				args = append(args, episodeArgs...)
				if libraryID != "" {
					clause += " AND ep.library_id = ?"
					args = append(args, libraryID)
				}
				clause += ")"
				clause = "(" + clause + ")"
			}
			whereClauses = append(whereClauses, clause)
			whereArgs = append(whereArgs, args...)
		}
		if mediaType != "" {
			whereClauses = append(whereClauses, "type = ?")
			whereArgs = append(whereArgs, mediaType)
		}
		if libraryID != "" {
			whereClauses = append(whereClauses, "library_id = ?")
			whereArgs = append(whereArgs, libraryID)
		}

		// Every version group is one logical item in admin listings too.
		// The shared predicate picks the available default (or a visible
		// sibling) and keeps count/pagination consistent with the rows.
		whereClauses = append(whereClauses, repository.VisibleVersionPredicate("media_items"))

		if len(whereClauses) == 0 {
			return "", nil
		}
		return " WHERE " + strings.Join(whereClauses, " AND "), whereArgs
	}

	// A read may find the FTS index missing or corrupt. Retry through the
	// original LIKE-only predicate; the final LIKE check makes both paths
	// return the same rows.
	load := func(useFTS bool) ([]model.MediaItem, int, error) {
		where, whereArgs := buildWhere(useFTS)

		var total int
		countQuery := "SELECT COUNT(*) FROM media_items" + where
		if err := h.db.QueryRowContext(r.Context(), countQuery, whereArgs...).Scan(&total); err != nil {
			return nil, 0, err
		}

		offset := (page - 1) * limit
		dataQuery := "SELECT " + repository.MediaColumns + " FROM media_items" + where + " ORDER BY " + orderBy + " LIMIT ? OFFSET ?"
		dataArgs := append(whereArgs, limit, offset)

		rows, err := h.db.QueryContext(r.Context(), dataQuery, dataArgs...)
		if err != nil {
			return nil, 0, err
		}

		items, err := repository.ScanMediaItemRows(rows)
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("failed to close rows", "error", cerr)
		}
		if err != nil {
			return nil, 0, err
		}
		return items, total, nil
	}

	useFTS, err := h.mediaRepo.ShouldUseMediaSearchFTS(r.Context(), q)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	items, total, err := load(useFTS)
	if err != nil && useFTS && repository.CanUseMediaSearchFTS(q) && repository.IsMediaSearchFTSError(err) {
		items, total, err = load(false)
	}
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	if items == nil {
		items = []model.MediaItem{}
	}

	result := make([]adminMediaItem, 0, len(items))
	for _, item := range items {
		result = append(result, adminMediaItem{MediaItem: item, Episodes: []model.MediaItem{}})
	}

	if grouped {
		if err := h.attachAdminEpisodes(r, result, q, libraryID); err != nil {
			response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
			return
		}
	}
	if err := h.attachAdminParentTitles(r, result); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	response.Success(w, map[string]interface{}{
		"items":       result,
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": totalPages,
	})
}

// attachAdminEpisodes fills each show in result with its episodes in
// season/episode order. When a search query matched the show only via
// an episode, only the matching episodes are attached.
func (h *AdminHandler) attachAdminEpisodes(r *http.Request, result []adminMediaItem, q, libraryID string) error {
	showIdx := map[string]int{}
	for i := range result {
		if result[i].Type == "show" {
			showIdx[result[i].ID] = i
		}
	}
	if len(showIdx) == 0 {
		return nil
	}

	ids := make([]string, 0, len(showIdx))
	for id := range showIdx {
		ids = append(ids, id)
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	epQuery := "SELECT " + repository.MediaColumns + " FROM media_items WHERE type = 'episode' AND parent_id IN (" + strings.Join(placeholders, ",") + ") AND " + repository.VisibleVersionPredicate("media_items")
	if libraryID != "" {
		epQuery += " AND library_id = ?"
		args = append(args, libraryID)
	}
	epQuery += " ORDER BY parent_id ASC, season ASC, episode ASC, created_at ASC, id ASC"

	rows, err := h.db.QueryContext(r.Context(), epQuery, args...)
	if err != nil {
		return err
	}
	episodes, err := repository.ScanMediaItemRows(rows)
	if cerr := rows.Close(); cerr != nil {
		slog.Warn("failed to close rows", "error", cerr)
	}
	if err != nil {
		return err
	}

	qLower := strings.ToLower(q)
	for _, ep := range episodes {
		i, ok := showIdx[ep.ParentID]
		if !ok {
			continue
		}
		if q != "" && !adminTitleMatches(result[i].MediaItem, qLower) && !adminTitleMatches(ep, qLower) {
			continue
		}
		result[i].Episodes = append(result[i].Episodes, ep)
	}
	for i := range result {
		result[i].EpisodeCount = len(result[i].Episodes)
	}
	return nil
}

// attachAdminParentTitles sets ParentTitle on episode rows from one
// batched lookup.
func (h *AdminHandler) attachAdminParentTitles(r *http.Request, result []adminMediaItem) error {
	seen := map[string]bool{}
	var parentIDs []string
	for i := range result {
		pid := result[i].ParentID
		if result[i].Type != "episode" || pid == "" || seen[pid] {
			continue
		}
		seen[pid] = true
		parentIDs = append(parentIDs, pid)
	}
	if len(parentIDs) == 0 {
		return nil
	}

	placeholders := make([]string, len(parentIDs))
	args := make([]any, len(parentIDs))
	for i, id := range parentIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	rows, err := h.db.QueryContext(r.Context(), "SELECT id, title FROM media_items WHERE id IN ("+strings.Join(placeholders, ",")+")", args...)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("failed to close rows", "error", cerr)
		}
	}()

	titles := map[string]string{}
	for rows.Next() {
		var id, title string
		if err := rows.Scan(&id, &title); err != nil {
			return err
		}
		titles[id] = title
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range result {
		result[i].ParentTitle = titles[result[i].ParentID]
	}
	return nil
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
	if limit < 1 {
		limit = 20
	}
	limit = min(limit, 100)
	libraryID := r.URL.Query().Get("library_id")
	query := "SELECT " + repository.MediaColumns + " FROM media_items WHERE status = 'missing'"
	var args []interface{}
	if libraryID != "" {
		query += " AND library_id = ?"
		args = append(args, libraryID)
	}
	query += " ORDER BY created_at DESC, id ASC LIMIT ? OFFSET ?"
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
	if items == nil {
		items = []model.MediaItem{}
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
	// A malformed body must not degrade into "delete missing items in
	// every library": reject anything that is not an empty body or a
	// valid JSON object.
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeInvalidJSON, "")
		return
	}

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
	if err := rows.Err(); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	// Release the query rows before writing on the same transaction.
	if cerr := rows.Close(); cerr != nil {
		slog.Warn("rows.Close failed", "error", cerr)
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
