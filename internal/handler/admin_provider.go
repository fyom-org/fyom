package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/provider"
	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/pkg/errors"
	"github.com/fyom/fyom/pkg/response"
)

// AdminProviderHandler handles CRUD for provider configuration.
// All endpoints require admin role — register behind RequireAdmin middleware.
type AdminProviderHandler struct {
	repo   *repository.ProviderRepository
	logger *slog.Logger
}

// NewAdminProviderHandler creates a new AdminProviderHandler.
func NewAdminProviderHandler(repo *repository.ProviderRepository, logger *slog.Logger) *AdminProviderHandler {
	return &AdminProviderHandler{repo: repo, logger: logger}
}

// allowedProviderTypes lists the provider types accepted by the POST handler.
// "local" is intentionally excluded — it is hardcoded at startup.
var allowedProviderTypes = map[string]bool{
	"s3":          true,
	"remote_fyom": true,
}

// redactedSecretValue replaces secret_access_key in API responses. Sending
// it back unchanged on update keeps the stored secret (see UpdateProvider).
const redactedSecretValue = "********"

// providerResponse is the API representation of a provider: the stored
// record with its secret redacted, plus derived health/usage annotations.
type providerResponse struct {
	model.ProviderRecord
	ConfigValid  bool   `json:"config_valid"`
	ConfigError  string `json:"config_error,omitempty"`
	ItemCount    int    `json:"item_count"`
	LibraryCount int    `json:"library_count"`
}

func (h *AdminProviderHandler) toResponse(rec model.ProviderRecord, usage map[string]repository.ProviderUsage) providerResponse {
	resp := providerResponse{ProviderRecord: rec}
	if u, ok := usage[rec.ID]; ok {
		resp.ItemCount = u.ItemCount
		resp.LibraryCount = u.LibraryCount
	}
	resp.Config = redactConfigSecrets(rec.Config)
	resp.ConfigValid, resp.ConfigError = validateProviderConfig(rec.Type, rec.Config)
	return resp
}

// validateProviderConfig reports whether the stored config is usable by a
// registered provider of this type, without exposing secret values.
func validateProviderConfig(providerType, config string) (bool, string) {
	switch providerType {
	case "local":
		return true, ""
	case "s3":
		if _, err := provider.ParseS3Config(unwrapConfigString(config)); err != nil {
			return false, err.Error()
		}
		return true, ""
	default:
		return false, "unsupported provider type"
	}
}

// unwrapConfigString accepts the legacy quoted-string config form
// (a JSON string containing JSON) sent by older clients, returning the
// inner JSON text. Object-form configs pass through unchanged.
func unwrapConfigString(config string) string {
	trimmed := strings.TrimSpace(config)
	if !strings.HasPrefix(trimmed, "\"") {
		return config
	}
	var inner string
	if err := json.Unmarshal([]byte(trimmed), &inner); err != nil {
		return config
	}
	return inner
}

// redactConfigSecrets replaces secret_access_key in a JSON config with the
// redaction sentinel. Unparseable configs are dropped to "{}" rather than
// echoed back verbatim.
func redactConfigSecrets(config string) string {
	var parsed map[string]json.RawMessage
	if err := json.Unmarshal([]byte(unwrapConfigString(config)), &parsed); err != nil {
		return "{}"
	}
	quoted, _ := json.Marshal(redactedSecretValue)
	changed := false
	for _, key := range []string{"secret_access_key", "session_token"} {
		raw, ok := parsed[key]
		if !ok {
			continue
		}
		var secret string
		if err := json.Unmarshal(raw, &secret); err == nil && secret != "" {
			parsed[key] = quoted
			changed = true
		}
	}
	if !changed {
		return unwrapConfigString(config)
	}
	out, err := json.Marshal(parsed)
	if err != nil {
		return "{}"
	}
	return string(out)
}

// substituteKeptSecret replaces the redaction sentinel in an incoming S3
// config with the currently stored secret, so clients can round-trip the
// redacted config returned by the list endpoint without losing the secret.
func substituteKeptSecret(incomingConfig, storedConfig string) (string, error) {
	var incoming provider.S3Config
	if err := json.Unmarshal([]byte(unwrapConfigString(incomingConfig)), &incoming); err != nil {
		return "", err
	}
	if incoming.SecretAccessKey != redactedSecretValue && incoming.SessionToken != redactedSecretValue {
		return unwrapConfigString(incomingConfig), nil
	}
	stored, err := provider.ParseS3Config(unwrapConfigString(storedConfig))
	if err != nil {
		return "", err
	}
	if incoming.SecretAccessKey == redactedSecretValue {
		incoming.SecretAccessKey = stored.SecretAccessKey
	}
	if incoming.SessionToken == redactedSecretValue {
		incoming.SessionToken = stored.SessionToken
	}
	out, err := json.Marshal(incoming)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (h *AdminProviderHandler) usageCounts(r *http.Request) map[string]repository.ProviderUsage {
	usage := map[string]repository.ProviderUsage{}
	counts, err := h.repo.UsageCounts(r.Context())
	if err != nil {
		h.logger.Error("failed to load provider usage counts", "err", err)
		return usage
	}
	return counts
}

// ListProviders returns all providers (enabled and disabled).
func (h *AdminProviderHandler) ListProviders(w http.ResponseWriter, r *http.Request) {
	providers, err := h.repo.List(r.Context())
	if err != nil {
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	if providers == nil {
		providers = []model.ProviderRecord{}
	}

	usage := h.usageCounts(r)
	out := make([]providerResponse, 0, len(providers))
	for _, rec := range providers {
		out = append(out, h.toResponse(rec, usage))
	}
	response.Success(w, out)
}

// CreateProvider creates a new provider record.
func (h *AdminProviderHandler) CreateProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          string          `json:"id"`
		Type        string          `json:"type"`
		DisplayName string          `json:"display_name"`
		Config      json.RawMessage `json:"config"`
		Enabled     bool            `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeInvalidJSON, "")
		return
	}

	// Validate ID.
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeIDRequired, "")
		return
	}
	if strings.Contains(req.ID, " ") {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeIDHasSpaces, "")
		return
	}
	if len(req.ID) > 64 {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeIDTooLong, "")
		return
	}
	if req.ID == "local" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeIDLocalReserved, "")
		return
	}

	// Validate type.
	if !allowedProviderTypes[req.Type] {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeTypeInvalid, "")
		return
	}

	// Validate display name.
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if req.DisplayName == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeDisplayNameRequired, "")
		return
	}
	if len(req.DisplayName) > 128 {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeDisplayNameTooLong, "")
		return
	}

	// Validate config is valid JSON.
	if req.Config != nil {
		var raw json.RawMessage
		if err := json.Unmarshal(req.Config, &raw); err != nil {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeConfigInvalidJSON, "")
			return
		}
	}

	// Default config to "{}" if not provided.
	configStr := unwrapConfigString(string(req.Config))
	if strings.TrimSpace(configStr) == "" {
		configStr = "{}"
	}

	// Type-specific validation: an S3 provider whose config cannot
	// construct it would be silently skipped at startup, surfacing only
	// as missing media later. Reject it here instead.
	if req.Type == "s3" {
		if _, err := provider.ParseS3Config(configStr); err != nil {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, err.Error())
			return
		}
	}

	record := &model.ProviderRecord{
		ID:          req.ID,
		Type:        req.Type,
		DisplayName: req.DisplayName,
		Config:      configStr,
		Enabled:     req.Enabled,
	}

	if err := h.repo.Create(r.Context(), record); err != nil {
		h.logger.Error("failed to create provider", "err", err)
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeFailedToCreateProvider, "")
		return
	}

	w.WriteHeader(http.StatusCreated)
	response.Success(w, h.toResponse(*record, nil))
}

// UpdateProvider partially updates display_name, config, and enabled for an
// existing provider. Omitted fields keep their stored values. A config whose
// secret_access_key equals the redaction sentinel keeps the stored secret.
func (h *AdminProviderHandler) UpdateProvider(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeMissingID, "")
		return
	}

	var req struct {
		DisplayName *string         `json:"display_name"`
		Config      json.RawMessage `json:"config"`
		Enabled     *bool           `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeInvalidJSON, "")
		return
	}

	stored, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		h.logger.Error("failed to load provider for update", "err", err)
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, "")
		return
	}
	if stored == nil {
		response.ErrorCode(w, http.StatusNotFound, errors.CodeProviderNotFound, "")
		return
	}

	updated := *stored

	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if name == "" {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeDisplayNameRequired, "")
			return
		}
		if len(name) > 128 {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeDisplayNameTooLong, "")
			return
		}
		updated.DisplayName = name
	}

	if req.Config != nil {
		var raw json.RawMessage
		if err := json.Unmarshal(req.Config, &raw); err != nil {
			response.ErrorCode(w, http.StatusBadRequest, errors.CodeConfigInvalidJSON, "")
			return
		}
		configStr := unwrapConfigString(string(req.Config))
		if stored.Type == "s3" {
			substituted, serr := substituteKeptSecret(configStr, stored.Config)
			if serr != nil {
				response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, serr.Error())
				return
			}
			configStr = substituted
			if _, serr := provider.ParseS3Config(configStr); serr != nil {
				response.ErrorCode(w, http.StatusBadRequest, errors.CodeValidation, serr.Error())
				return
			}
		}
		updated.Config = configStr
	}

	if req.Enabled != nil {
		if id == "local" && !*req.Enabled {
			response.ErrorCode(w, http.StatusConflict, errors.CodeConflict, "built-in local provider cannot be disabled")
			return
		}
		updated.Enabled = *req.Enabled
	}

	if err := h.repo.Update(r.Context(), &updated); err != nil {
		if strings.Contains(err.Error(), "provider not found") {
			response.ErrorCode(w, http.StatusNotFound, errors.CodeProviderNotFound, "")
			return
		}
		h.logger.Error("failed to update provider", "err", err)
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeFailedToUpdateProvider, "")
		return
	}

	response.Success(w, h.toResponse(updated, h.usageCounts(r)))
}

// DeleteProvider removes a provider record.
func (h *AdminProviderHandler) DeleteProvider(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		response.ErrorCode(w, http.StatusBadRequest, errors.CodeMissingID, "")
		return
	}

	if id == "local" {
		response.ErrorCode(w, http.StatusConflict, errors.CodeConflict, "built-in local provider cannot be deleted")
		return
	}

	if err := h.repo.Delete(r.Context(), id); err != nil {
		errStr := err.Error()
		if strings.Contains(errStr, "provider not found") {
			response.ErrorCode(w, http.StatusNotFound, errors.CodeProviderNotFound, "")
			return
		}
		if strings.Contains(errStr, "still reference it") {
			response.ErrorCode(w, http.StatusConflict, errors.CodeConflict, errStr)
			return
		}
		h.logger.Error("failed to delete provider", "err", err)
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeFailedToDeleteProvider, "")
		return
	}

	response.NoContent(w)
}
