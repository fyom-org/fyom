// Package handler implements the HTTP API endpoints for fyom.
package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	fyommiddleware "github.com/fyom/fyom/internal/middleware"
	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/internal/service"
	"github.com/fyom/fyom/pkg/errors"
	"github.com/fyom/fyom/pkg/locale"
	"github.com/fyom/fyom/pkg/response"
	"golang.org/x/crypto/bcrypt"
)

// AuthHandler handles authentication endpoints.
type AuthHandler struct {
	authService   *service.AuthService
	userRepo      *repository.UserRepository
	settingRepo   *repository.SystemSettingRepository
	jwtSecret     string
	tokenTTLHours int
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(
	userRepo *repository.UserRepository,
	libPermRepo *repository.LibraryPermissionRepository,
	settingRepo *repository.SystemSettingRepository,
	jwtSecret string,
	tokenTTLHours int,
) *AuthHandler {
	return &AuthHandler{
		authService:   service.NewAuthService(userRepo, libPermRepo, jwtSecret, tokenTTLHours),
		userRepo:      userRepo,
		settingRepo:   settingRepo,
		jwtSecret:     jwtSecret,
		tokenTTLHours: tokenTTLHours,
	}
}

// GetAuthService returns the internal auth service for use by other handlers.
func (h *AuthHandler) GetAuthService() *service.AuthService {
	return h.authService
}

// RegisterRequest represents a registration request body.
type RegisterRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// RegisterResponse represents a registration response.
type RegisterResponse struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// LoginRequest represents a login request body.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginResponse represents a login response.
type LoginResponse struct {
	AccessToken string      `json:"access_token"`
	Token       string      `json:"token,omitempty"`
	TokenType   string      `json:"token_type"`
	ExpiresIn   int         `json:"expires_in"`
	User        *model.User `json:"user"`
}

// Register creates a new user account.
//
// Registration is open while the system has zero users (first-run
// self-registration; that first account becomes admin in the auth
// service). Once any user exists, registration follows the
// allow_registration setting (default closed).
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	userCount, err := h.userRepo.Count(r.Context())
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	allowReg, err := h.settingRepo.GetSetting(r.Context(), "allow_registration")
	if userCount > 0 && (err != nil || allowReg != "true") {
		response.ErrorCode(w, http.StatusForbidden, errors.CodeRegistrationDisabled, "")
		return
	}

	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, "")
		return
	}

	req.Username = strings.TrimSpace(req.Username)

	if req.Username == "" || req.Password == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, "")
		return
	}

	user, err := h.authService.Register(r.Context(), req.Username, req.Password)
	if err != nil {
		if appErr, ok := errors.IsAppError(err); ok {
			response.AppError(w, appErr)
			return
		}

		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	response.Created(w, RegisterResponse{
		ID:       user.ID,
		Username: user.Username,
		Role:     user.Role,
	})
}

// Login authenticates a user and returns a JWT.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, "")
		return
	}

	req.Username = strings.TrimSpace(req.Username)

	if req.Username == "" || req.Password == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, "")
		return
	}

	token, user, err := h.authService.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		if appErr, ok := errors.IsAppError(err); ok {
			response.AppError(w, appErr)
			return
		}

		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	user = sanitizeUser(user)

	response.Success(w, LoginResponse{
		AccessToken: token,
		Token:       token,
		TokenType:   "Bearer",
		ExpiresIn:   h.tokenTTLSeconds(),
		User:        user,
	})
}

// Me returns the current authenticated user.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID, _ := fyommiddleware.GetUserID(r).(string)
	if userID == "" {
		response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, "")
		return
	}

	user, err := h.authService.GetUserByID(r.Context(), userID)
	if err != nil || user == nil {
		response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, "")
		return
	}

	response.Success(w, sanitizeUser(user))
}

// ChangePasswordRequest holds the password change form data.
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

// UpdatePreferencesRequest represents a user preferences update body.
//
// Currently only preferred_language is supported. Additional preference
// fields may be added in the future without breaking this endpoint.
type UpdatePreferencesRequest struct {
	PreferredLanguage string `json:"preferred_language"`
}

// ChangePassword allows the authenticated user to change their password.
// The current (old) password is mandatory.
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, _ := fyommiddleware.GetUserID(r).(string)
	if userID == "" {
		response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, "")
		return
	}

	var req ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, "")
		return
	}

	if req.NewPassword == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeNewPasswordRequired, "")
		return
	}

	user, err := h.authService.GetUserByID(r.Context(), userID)
	if err != nil || user == nil {
		response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, "")
		return
	}

	if req.OldPassword == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeOldPasswordRequired, "")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.OldPassword)); err != nil {
		response.ErrorCode(w, http.StatusUnauthorized, errors.CodeInvalidCredentials, "")
		return
	}

	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	if err := h.authService.UpdatePassword(r.Context(), userID, string(hashedBytes)); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	user, err = h.authService.GetUserByID(r.Context(), userID)
	if err != nil || user == nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	response.Success(w, map[string]interface{}{
		"user": sanitizeUser(user),
	})
}

// UpdatePreferences allows the authenticated user to update their preferences.
//
// Currently supports:
//   - preferred_language: a locale code ("en", "zh") or "" to clear preference.
//
// Validation:
//   - preferred_language must be in pkg/locale.SupportedLocales, or empty.
//   - Invalid codes return 400.
//
// Response: the updated sanitized user object (so the frontend can update its
// store without an extra GET /auth/me round-trip).
func (h *AuthHandler) UpdatePreferences(w http.ResponseWriter, r *http.Request) {
	userID, _ := fyommiddleware.GetUserID(r).(string)
	if userID == "" {
		response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, "")
		return
	}

	var req UpdatePreferencesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, "")
		return
	}

	if !locale.IsValid(req.PreferredLanguage) {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeUnsupportedLocale, "unsupported locale: "+req.PreferredLanguage)
		return
	}

	if err := h.userRepo.UpdatePreferredLanguage(r.Context(), userID, req.PreferredLanguage); err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	user, err := h.authService.GetUserByID(r.Context(), userID)
	if err != nil || user == nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}

	response.Success(w, map[string]interface{}{
		"user": sanitizeUser(user),
	})
}

func (h *AuthHandler) tokenTTLSeconds() int {
	if h.tokenTTLHours <= 0 {
		return 24 * 3600
	}

	return h.tokenTTLHours * 3600
}

func sanitizeUser(user *model.User) *model.User {
	if user == nil {
		return nil
	}

	sanitized := *user
	sanitized.Password = ""

	return &sanitized
}
