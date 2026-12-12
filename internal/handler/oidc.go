package handler

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2"

	"github.com/fyom/fyom/internal/config"
	"github.com/fyom/fyom/internal/service"
	"github.com/fyom/fyom/pkg/errors"
	"github.com/fyom/fyom/pkg/response"
)

const (
	oidcStateCookie    = "fyom_oidc_state"
	oidcVerifierCookie = "fyom_oidc_verifier"
	oidcNonceCookie    = "fyom_oidc_nonce"
	oidcCookiePath     = "/api/v1/auth/oidc"
	oidcCookieMaxAge   = 300
)

// OIDCHandler exposes the OIDC login endpoints. While OIDC is not
// configured, Login/Callback/Exchange behave as 404 and Config
// reports enabled=false.
type OIDCHandler struct {
	svc             *service.OIDCService
	tokenTTLSeconds int
}

// NewOIDCHandler creates an OIDCHandler.
func NewOIDCHandler(svc *service.OIDCService, tokenTTLSeconds int) *OIDCHandler {
	return &OIDCHandler{svc: svc, tokenTTLSeconds: tokenTTLSeconds}
}

// resolved returns the effective config, or writes 404 when OIDC
// is not currently usable.
func (h *OIDCHandler) resolved(w http.ResponseWriter, r *http.Request) (config.OIDC, bool) {
	if h.svc == nil {
		response.ErrorCode(w, http.StatusNotFound, errors.CodeResourceNotFound, "")
		return config.OIDC{}, false
	}
	cfg, enabled := h.svc.EffectiveConfig(r.Context())
	if !enabled {
		response.ErrorCode(w, http.StatusNotFound, errors.CodeResourceNotFound, "")
		return cfg, false
	}
	return cfg, true
}

// Config reports whether OIDC login is available (public, no secrets).
func (h *OIDCHandler) Config(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		response.Success(w, map[string]interface{}{"enabled": false})
		return
	}
	cfg, enabled := h.svc.EffectiveConfig(r.Context())
	if !enabled {
		response.Success(w, map[string]interface{}{"enabled": false})
		return
	}
	name := strings.TrimSpace(cfg.DisplayName)
	if name == "" {
		name = "SSO"
	}
	response.Success(w, map[string]interface{}{"enabled": true, "display_name": name})
}

func (h *OIDCHandler) redirectURI(r *http.Request, cfg config.OIDC) string {
	if configured := strings.TrimSpace(cfg.RedirectURI); configured != "" {
		return configured
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host + oidcCookiePath + "/callback"
}

func (h *OIDCHandler) setOIDCCookies(w http.ResponseWriter, r *http.Request, state, verifier, nonce string) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	for _, c := range []struct{ name, value string }{
		{oidcStateCookie, state},
		{oidcVerifierCookie, verifier},
		{oidcNonceCookie, nonce},
	} {
		http.SetCookie(w, &http.Cookie{
			Name:     c.name,
			Value:    c.value,
			Path:     oidcCookiePath,
			MaxAge:   oidcCookieMaxAge,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
}

func (h *OIDCHandler) clearOIDCCookies(w http.ResponseWriter) {
	for _, name := range []string{oidcStateCookie, oidcVerifierCookie, oidcNonceCookie} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     oidcCookiePath,
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
	}
}

func randomHex(bytesLen int) string {
	b := make([]byte, bytesLen)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

// fail logs the rejection and redirects to the login page with a
// generic error flag (details never reach the browser).
func (h *OIDCHandler) fail(w http.ResponseWriter, r *http.Request, reason string, err error) {
	attrs := []any{"reason", reason, "path", r.URL.Path}
	if err != nil {
		attrs = append(attrs, "error", err)
	}
	slog.Warn("auth_rejected", attrs...)
	h.clearOIDCCookies(w)
	http.Redirect(w, r, "/login?oidc_error=1", http.StatusFound)
}

// Login starts the OIDC authorization-code flow.
func (h *OIDCHandler) Login(w http.ResponseWriter, r *http.Request) {
	cfg, ok := h.resolved(w, r)
	if !ok {
		return
	}
	state := randomHex(16)
	nonce := randomHex(16)
	verifier := oauth2.GenerateVerifier()
	if state == "" || nonce == "" {
		h.fail(w, r, "oidc_state_generation_failed", nil)
		return
	}
	h.setOIDCCookies(w, r, state, verifier, nonce)
	authURL, err := h.svc.AuthorizationURL(r.Context(), h.redirectURI(r, cfg), state, nonce, verifier)
	if err != nil {
		h.fail(w, r, "oidc_discovery_failed", err)
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

// Callback completes the flow and redirects to the login page
// carrying only a one-time exchange code.
func (h *OIDCHandler) Callback(w http.ResponseWriter, r *http.Request) {
	cfg, ok := h.resolved(w, r)
	if !ok {
		return
	}
	if qErr := r.URL.Query().Get("error"); qErr != "" {
		h.fail(w, r, "oidc_provider_error", nil)
		return
	}
	stateCookie, err1 := r.Cookie(oidcStateCookie)
	verifierCookie, err2 := r.Cookie(oidcVerifierCookie)
	nonceCookie, err3 := r.Cookie(oidcNonceCookie)
	if err1 != nil || err2 != nil || err3 != nil {
		h.fail(w, r, "oidc_state_missing", nil)
		return
	}
	state := r.URL.Query().Get("state")
	if subtle.ConstantTimeCompare([]byte(state), []byte(stateCookie.Value)) != 1 {
		h.fail(w, r, "oidc_state_mismatch", nil)
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		h.fail(w, r, "oidc_code_missing", nil)
		return
	}

	token, user, err := h.svc.Exchange(r.Context(), code, verifierCookie.Value, nonceCookie.Value, h.redirectURI(r, cfg))
	if err != nil {
		h.fail(w, r, "oidc_exchange_failed", err)
		return
	}

	h.clearOIDCCookies(w)
	exchangeCode := h.svc.IssueCode(token, user)
	http.Redirect(w, r, "/login?oidc_code="+url.QueryEscape(exchangeCode), http.StatusFound)
}

// Exchange redeems a one-time OIDC handoff code for a session,
// returning the same payload shape as password login.
func (h *OIDCHandler) Exchange(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.resolved(w, r); !ok {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Code == "" {
		response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, "")
		return
	}
	token, user, err := h.svc.RedeemCode(req.Code)
	if err != nil {
		slog.Warn("auth_rejected", "reason", "oidc_code_invalid", "path", r.URL.Path, "error", err)
		response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, "")
		return
	}
	response.Success(w, LoginResponse{
		AccessToken: token,
		Token:       token,
		TokenType:   "Bearer",
		ExpiresIn:   h.tokenTTLSeconds,
		User:        sanitizeUser(user),
	})
}
