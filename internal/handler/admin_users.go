package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	fyommiddleware "github.com/fyom-org/fyom/internal/middleware"
	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
	fyomerrors "github.com/fyom-org/fyom/pkg/errors"
	"github.com/fyom-org/fyom/pkg/response"
	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
)

// AdminUserHandler manages local user accounts. It is intentionally
// separate from AdminHandler: user lifecycle has different invariants
// from media and library management.
type AdminUserHandler struct {
	users    *repository.UserRepository
	libPerms *repository.LibraryPermissionRepository
}

// NewAdminUserHandler creates a user-management handler.
func NewAdminUserHandler(users *repository.UserRepository, libPerms *repository.LibraryPermissionRepository) *AdminUserHandler {
	return &AdminUserHandler{users: users, libPerms: libPerms}
}

type adminUserResponse struct {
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

type createUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type updateUserRequest struct {
	Role     string `json:"role"`
	Disabled bool   `json:"disabled"`
}

type resetPasswordRequest struct {
	Password string `json:"password"`
}

func adminUserResponseFor(u *model.User, currentID string) adminUserResponse {
	return adminUserResponse{
		ID:                u.ID,
		Username:          u.Username,
		Role:              u.Role,
		Disabled:          u.Disabled,
		PreferredLanguage: u.PreferredLanguage,
		OIDC:              u.OIDCIssuer != "" || u.OIDCSubject != "",
		Current:           u.ID == currentID,
		CreatedAt:         u.CreatedAt,
		UpdatedAt:         u.UpdatedAt,
	}
}

func currentAdminID(r *http.Request) string {
	id, _ := fyommiddleware.GetUserID(r).(string)
	return id
}

func validManagedRole(role string) bool {
	return role == model.RoleAdmin || role == model.RoleUser
}

func validPassword(password string) bool {
	return len(password) >= 8 && len(password) <= 72
}

func validUsername(username string) bool {
	chars := utf8.RuneCountInString(username)
	if chars < 3 || chars > 64 {
		return false
	}
	if strings.IndexFunc(username, unicode.IsControl) >= 0 {
		return false
	}
	return !strings.EqualFold(username, model.RoleGuest) && strings.TrimSpace(username) == username
}

// List returns all users, including the singleton guest, with no secrets.
func (h *AdminUserHandler) List(w http.ResponseWriter, r *http.Request) {
	users, err := h.users.ListForAdmin(r.Context())
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	current := currentAdminID(r)
	result := make([]adminUserResponse, 0, len(users))
	for _, u := range users {
		result = append(result, adminUserResponseFor(u, current))
	}
	response.Success(w, result)
}

// Create makes a local account with an admin-selected role and password.
func (h *AdminUserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "invalid request body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Role = strings.TrimSpace(req.Role)
	if req.Role == "" {
		req.Role = model.RoleUser
	}
	if !validUsername(req.Username) {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "username must be 3-64 characters and not reserved")
		return
	}
	if !validManagedRole(req.Role) {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "role must be admin or user")
		return
	}
	if !validPassword(req.Password) {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "password must be 8-72 characters")
		return
	}
	existing, err := h.users.GetByUsername(r.Context(), req.Username)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	if existing != nil {
		response.ErrorCode(w, http.StatusConflict, fyomerrors.CodeConflict, "username already exists")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	u := &model.User{Username: req.Username, Password: string(hash), Role: req.Role}
	if err := h.users.Create(r.Context(), u); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			response.ErrorCode(w, http.StatusConflict, fyomerrors.CodeConflict, "username already exists")
			return
		}
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	if h.libPerms != nil {
		_ = h.libPerms.GrantAllLibraries(r.Context(), u.ID)
	}
	response.Created(w, adminUserResponseFor(u, currentAdminID(r)))
}

// Update changes role and disabled state. It never changes passwords or
// identity-provider linkage.
func (h *AdminUserHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "user id is required")
		return
	}
	var req updateUserRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "invalid request body")
		return
	}
	req.Role = strings.TrimSpace(req.Role)
	if !validManagedRole(req.Role) {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "role must be admin or user")
		return
	}
	current := currentAdminID(r)
	target, err := h.users.GetByID(r.Context(), id)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	if target == nil {
		response.ErrorCode(w, http.StatusNotFound, fyomerrors.CodeResourceNotFound, "user not found")
		return
	}
	if target.Role == model.RoleGuest {
		response.ErrorCode(w, http.StatusForbidden, fyomerrors.CodeForbidden, "guest account is managed by the system")
		return
	}
	if target.ID == current && (req.Role != model.RoleAdmin || req.Disabled) {
		response.ErrorCode(w, http.StatusConflict, fyomerrors.CodeConflict, "cannot remove your own admin access")
		return
	}
	if err := h.users.UpdateAccess(r.Context(), id, req.Role, req.Disabled); err != nil {
		h.writeUserMutationError(w, err)
		return
	}
	updated, err := h.users.GetByID(r.Context(), id)
	if err != nil || updated == nil {
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	response.Success(w, adminUserResponseFor(updated, current))
}

// ResetPassword sets a new local password. OIDC-only accounts are
// excluded: their local password is deliberately random and unusable.
func (h *AdminUserHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "user id is required")
		return
	}
	var req resetPasswordRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "invalid request body")
		return
	}
	if !validPassword(req.Password) {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "password must be 8-72 characters")
		return
	}
	target, err := h.users.GetByID(r.Context(), id)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	if target == nil {
		response.ErrorCode(w, http.StatusNotFound, fyomerrors.CodeResourceNotFound, "user not found")
		return
	}
	if target.ID == currentAdminID(r) {
		response.ErrorCode(w, http.StatusConflict, fyomerrors.CodeConflict, "use the profile page to change your own password")
		return
	}
	if target.Role == model.RoleGuest || target.OIDCIssuer != "" || target.OIDCSubject != "" {
		response.ErrorCode(w, http.StatusForbidden, fyomerrors.CodeForbidden, "password is not managed for this account")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	if err := h.users.UpdatePassword(r.Context(), id, string(hash)); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	updated, err := h.users.GetByID(r.Context(), id)
	if err != nil || updated == nil {
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
		return
	}
	response.Success(w, adminUserResponseFor(updated, currentAdminID(r)))
}

// Delete removes a user and all user-owned state.
func (h *AdminUserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		response.ErrorCode(w, http.StatusBadRequest, fyomerrors.CodeValidation, "user id is required")
		return
	}
	if id == currentAdminID(r) {
		response.ErrorCode(w, http.StatusConflict, fyomerrors.CodeConflict, "cannot delete your own account")
		return
	}
	if err := h.users.DeleteManagedUser(r.Context(), id); err != nil {
		h.writeUserMutationError(w, err)
		return
	}
	response.Success(w, map[string]any{"id": id})
}

func (h *AdminUserHandler) writeUserMutationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrUserNotFound):
		response.ErrorCode(w, http.StatusNotFound, fyomerrors.CodeResourceNotFound, "user not found")
	case errors.Is(err, repository.ErrSystemUser):
		response.ErrorCode(w, http.StatusForbidden, fyomerrors.CodeForbidden, "guest account is managed by the system")
	case errors.Is(err, repository.ErrLastActiveAdmin):
		response.ErrorCode(w, http.StatusConflict, fyomerrors.CodeConflict, "cannot remove the last active administrator")
	default:
		response.ErrorCode(w, http.StatusInternalServerError, fyomerrors.CodeInternal, "")
	}
}
