package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	oidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/oauth2"

	"github.com/fyom/fyom/internal/config"
	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
)

// OIDCService implements single-issuer OIDC login for fyom: provider
// discovery, authorization-code exchange with PKCE, ID-token
// verification, identity linking/provisioning, and one-time handoff
// codes. It issues the same session JWTs as password login, so the
// auth middleware and RBAC layers are unchanged.
type OIDCService struct {
	cfg         config.OIDC
	auth        *AuthService
	userRepo    *repository.UserRepository
	settingRepo *repository.SystemSettingRepository

	mu          sync.Mutex
	provider    *oidc.Provider
	oauth2Cfg   *oauth2.Config
	providerErr error
	providerOK  bool
	providerKey string

	codesMu sync.Mutex
	codes   map[string]oidcCodeEntry
}

type oidcCodeEntry struct {
	token   string
	user    model.User
	expires time.Time
}

// oidcCodeTTL bounds how long a one-time exchange code stays valid.
const oidcCodeTTL = 5 * time.Minute

// NewOIDCService creates an OIDCService.
func NewOIDCService(cfg config.OIDC, auth *AuthService, userRepo *repository.UserRepository, settingRepo *repository.SystemSettingRepository) *OIDCService {
	return &OIDCService{
		cfg:         cfg,
		auth:        auth,
		userRepo:    userRepo,
		settingRepo: settingRepo,
		codes:       make(map[string]oidcCodeEntry),
	}
}

// Resolve computes the effective OIDC configuration for one
// operation. Precedence (lowest to highest): file/base values,
// then DB panel settings when present, then FYOM_AUTH_OIDC_*
// environment variables (re-read live, so they always win over
// the panel). A configured file/env client secret always wins
// over the DB-stored one.
func (s *OIDCService) Resolve(ctx context.Context) config.OIDC {
	cfg := s.cfg
	if s.settingRepo != nil {
		if rows, err := s.settingRepo.List(ctx); err == nil {
			m := make(map[string]string, len(rows))
			for _, row := range rows {
				m[row.Key] = row.Value
			}
			applyString := func(key string, dst *string) {
				if v, ok := m[key]; ok && v != "" {
					*dst = v
				}
			}
			applyBool := func(key string, dst *bool) {
				if v, ok := m[key]; ok {
					*dst = v == "true"
				}
			}
			applyString("oidc_issuer", &cfg.Issuer)
			applyString("oidc_client_id", &cfg.ClientID)
			applyString("oidc_redirect_uri", &cfg.RedirectURI)
			applyString("oidc_display_name", &cfg.DisplayName)
			applyString("oidc_username_claim", &cfg.UsernameClaim)
			applyString("oidc_admin_claim", &cfg.AdminClaim)
			applyBool("oidc_enabled", &cfg.Enabled)
			applyBool("oidc_auto_register", &cfg.AutoRegister)
			applyBool("oidc_link_by_verified_email", &cfg.LinkByVerifiedEmail)
			if v, ok := m["oidc_scopes"]; ok && v != "" {
				var scopes []string
				if json.Unmarshal([]byte(v), &scopes) == nil && len(scopes) > 0 {
					cfg.Scopes = scopes
				}
			}
			if v, ok := m["oidc_admin_values"]; ok && v != "" {
				var values []string
				if json.Unmarshal([]byte(v), &values) == nil {
					cfg.AdminValues = values
				}
			}
			if strings.TrimSpace(cfg.ClientSecret) == "" {
				cfg.ClientSecret = m["oidc_client_secret"]
			}
		}
	}
	applyEnvString := func(envName string, dst *string) {
		if v, ok := os.LookupEnv(envName); ok {
			*dst = v
		}
	}
	applyEnvBool := func(envName string, dst *bool) {
		if v, ok := os.LookupEnv(envName); ok {
			*dst = v == "true"
		}
	}
	applyEnvString("FYOM_AUTH_OIDC_ISSUER", &cfg.Issuer)
	applyEnvString("FYOM_AUTH_OIDC_CLIENT_ID", &cfg.ClientID)
	applyEnvString("FYOM_AUTH_OIDC_CLIENT_SECRET", &cfg.ClientSecret)
	applyEnvString("FYOM_AUTH_OIDC_REDIRECT_URI", &cfg.RedirectURI)
	applyEnvString("FYOM_AUTH_OIDC_DISPLAY_NAME", &cfg.DisplayName)
	applyEnvString("FYOM_AUTH_OIDC_USERNAME_CLAIM", &cfg.UsernameClaim)
	applyEnvString("FYOM_AUTH_OIDC_ADMIN_CLAIM", &cfg.AdminClaim)
	applyEnvBool("FYOM_AUTH_OIDC_ENABLED", &cfg.Enabled)
	applyEnvBool("FYOM_AUTH_OIDC_AUTO_REGISTER", &cfg.AutoRegister)
	applyEnvBool("FYOM_AUTH_OIDC_LINK_BY_VERIFIED_EMAIL", &cfg.LinkByVerifiedEmail)
	applyEnvList := func(envName string, dst *[]string) {
		v, ok := os.LookupEnv(envName)
		if !ok || strings.TrimSpace(v) == "" {
			return
		}
		if strings.HasPrefix(strings.TrimSpace(v), "[") {
			var arr []string
			if json.Unmarshal([]byte(v), &arr) == nil {
				*dst = arr
			}
			return
		}
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		*dst = out
	}
	applyEnvList("FYOM_AUTH_OIDC_SCOPES", &cfg.Scopes)
	applyEnvList("FYOM_AUTH_OIDC_ADMIN_VALUES", &cfg.AdminValues)
	return cfg
}

// EffectiveConfig resolves the effective configuration and whether
// OIDC login is usable (enabled with issuer and client configured).
// A partially configured section is treated as disabled rather
// than failing startup.
func (s *OIDCService) EffectiveConfig(ctx context.Context) (config.OIDC, bool) {
	cfg := s.Resolve(ctx)
	enabled := cfg.Enabled && strings.TrimSpace(cfg.Issuer) != "" && strings.TrimSpace(cfg.ClientID) != ""
	return cfg, enabled
}

// Enabled reports whether OIDC login is currently usable.
func (s *OIDCService) Enabled(ctx context.Context) bool {
	_, enabled := s.EffectiveConfig(ctx)
	return enabled
}

// DisplayName returns the configured login button label.
func (s *OIDCService) DisplayName(ctx context.Context) string {
	if name := strings.TrimSpace(s.Resolve(ctx).DisplayName); name != "" {
		return name
	}
	return "SSO"
}

func scopesFor(cfg config.OIDC) []string {
	if len(cfg.Scopes) > 0 {
		return cfg.Scopes
	}
	return []string{oidc.ScopeOpenID, "profile", "email"}
}

// ensureProvider lazily performs OIDC discovery and caches the
// provider/config keyed by issuer+client+secret, so panel changes
// take effect on the next login without a restart.
func (s *OIDCService) ensureProvider(ctx context.Context, cfg config.OIDC) (*oidc.Provider, *oauth2.Config, error) {
	key := providerCacheKey(cfg)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.providerOK && s.providerKey == key {
		return s.provider, s.oauth2Cfg, nil
	}
	if s.providerErr != nil && s.providerKey == key {
		return nil, nil, s.providerErr
	}
	provider, err := oidc.NewProvider(ctx, cfg.Issuer)
	s.providerKey = key
	if err != nil {
		s.providerErr = fmt.Errorf("oidc discovery: %w", err)
		s.providerOK = false
		return nil, nil, s.providerErr
	}
	s.provider = provider
	s.providerErr = nil
	s.oauth2Cfg = &oauth2.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		Endpoint:     provider.Endpoint(),
		Scopes:       scopesFor(cfg),
	}
	s.providerOK = true
	return s.provider, s.oauth2Cfg, nil
}

func providerCacheKey(cfg config.OIDC) string {
	sum := sha256.Sum256([]byte(cfg.ClientSecret))
	return cfg.Issuer + "|" + cfg.ClientID + "|" + hex.EncodeToString(sum[:8])
}

// AuthorizationURL builds the IdP authorize URL for the login
// redirect, binding state, nonce and PKCE challenge.
func (s *OIDCService) AuthorizationURL(ctx context.Context, redirectURI, state, nonce, verifier string) (string, error) {
	cfg := s.Resolve(ctx)
	_, oauthCfg, err := s.ensureProvider(ctx, cfg)
	if err != nil {
		return "", err
	}
	oauthCopy := *oauthCfg
	oauthCopy.RedirectURL = redirectURI
	return oauthCopy.AuthCodeURL(
		state,
		oidc.Nonce(nonce),
		oauth2.SetAuthURLParam("code_challenge", pkceChallenge(verifier)),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	), nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Exchange completes the authorization-code flow: exchanges the code
// (with PKCE verifier), verifies the ID token (signature, issuer,
// audience, expiry via go-oidc), checks the nonce, then finds,
// links or provisions the fyom user and mints a session token.
func (s *OIDCService) Exchange(ctx context.Context, code, verifier, nonce, redirectURI string) (string, *model.User, error) {
	eff := s.Resolve(ctx)
	provider, oauthCfg, err := s.ensureProvider(ctx, eff)
	if err != nil {
		return "", nil, err
	}
	oauthCopy := *oauthCfg
	oauthCopy.RedirectURL = redirectURI

	oauthToken, err := oauthCopy.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", nil, fmt.Errorf("oidc code exchange: %w", err)
	}
	rawIDToken, ok := oauthToken.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return "", nil, fmt.Errorf("oidc exchange: no id_token in token response")
	}

	verifierOIDC := provider.Verifier(&oidc.Config{ClientID: eff.ClientID})
	idToken, err := verifierOIDC.Verify(ctx, rawIDToken)
	if err != nil {
		return "", nil, fmt.Errorf("oidc id_token verification: %w", err)
	}
	if nonce != "" && idToken.Nonce != nonce {
		return "", nil, fmt.Errorf("oidc id_token nonce mismatch")
	}

	var claims map[string]interface{}
	if err := idToken.Claims(&claims); err != nil {
		return "", nil, fmt.Errorf("oidc claims: %w", err)
	}
	subject := idToken.Subject
	issuer := idToken.Issuer
	if subject == "" {
		return "", nil, fmt.Errorf("oidc id_token missing subject")
	}

	user, err := s.userRepo.GetByOIDCSubject(ctx, issuer, subject)
	if err != nil {
		return "", nil, fmt.Errorf("lookup oidc identity: %w", err)
	}
	if user != nil {
		return s.finishLogin(user)
	}

	if eff.LinkByVerifiedEmail {
		if email := claimString(claims, "email"); email != "" && claimBool(claims, "email_verified") {
			if existing, lookupErr := s.userRepo.GetByUsername(ctx, email); lookupErr == nil && existing != nil && !existing.IsGuest() {
				if err := s.userRepo.SetOIDCIdentity(ctx, existing.ID, issuer, subject); err != nil {
					return "", nil, fmt.Errorf("link oidc identity: %w", err)
				}
				slog.Info("oidc identity linked by verified email", "user_id", existing.ID, "issuer", issuer)
				return s.finishLogin(existing)
			}
		}
	}

	if !eff.AutoRegister {
		return "", nil, fmt.Errorf("oidc auto-registration is disabled")
	}

	user, err = s.provisionUser(ctx, eff, issuer, subject, claims)
	if err != nil {
		return "", nil, err
	}
	return s.finishLogin(user)
}

func (s *OIDCService) finishLogin(user *model.User) (string, *model.User, error) {
	token, err := s.auth.issueToken(user)
	if err != nil {
		return "", nil, err
	}
	user.Password = ""
	return token, user, nil
}

func (s *OIDCService) provisionUser(ctx context.Context, cfg config.OIDC, issuer, subject string, claims map[string]interface{}) (*model.User, error) {
	username := s.deriveUsername(cfg, claims, subject)
	role := s.determineRole(ctx, cfg, claims)

	randomPw := make([]byte, 32)
	if _, err := rand.Read(randomPw); err != nil {
		return nil, fmt.Errorf("generate oidc password: %w", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(randomPw)), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash oidc password: %w", err)
	}

	user := &model.User{
		Username:    username,
		Password:    string(hash),
		Role:        role,
		OIDCIssuer:  issuer,
		OIDCSubject: subject,
	}
	if err := s.userRepo.Create(ctx, user); err != nil {
		// Username collision: retry once with a subject-derived suffix.
		user.Username = username + "_oidc_" + shortSubject(subject)
		if retryErr := s.userRepo.Create(ctx, user); retryErr != nil {
			return nil, fmt.Errorf("provision oidc user: %w", retryErr)
		}
	}

	if s.auth.libPermRepo != nil {
		_ = s.auth.libPermRepo.GrantAllLibraries(ctx, user.ID)
	}
	slog.Info("oidc user provisioned", "user_id", user.ID, "username", user.Username, "role", role, "issuer", issuer)
	user.Password = ""
	return user, nil
}

func (s *OIDCService) determineRole(ctx context.Context, cfg config.OIDC, claims map[string]interface{}) string {
	if cfg.AdminClaim != "" && len(cfg.AdminValues) > 0 && claimContains(claims[cfg.AdminClaim], cfg.AdminValues) {
		return "admin"
	}
	// Mirror password registration: the very first account is admin.
	count, err := s.userRepo.Count(ctx)
	if err == nil && count == 0 {
		return "admin"
	}
	return "user"
}

// deriveUsername resolves a login username from claims in priority
// order: configured username claim, preferred_username, email local
// part, name, then a subject-derived fallback.
func (s *OIDCService) deriveUsername(cfg config.OIDC, claims map[string]interface{}, subject string) string {
	candidates := []string{}
	if cfg.UsernameClaim != "" {
		candidates = append(candidates, claimString(claims, cfg.UsernameClaim))
	}
	candidates = append(candidates, claimString(claims, "preferred_username"))
	if email := claimString(claims, "email"); email != "" {
		if at := strings.Index(email, "@"); at > 0 {
			candidates = append(candidates, email[:at])
		} else {
			candidates = append(candidates, email)
		}
	}
	candidates = append(candidates, claimString(claims, "name"))

	for _, candidate := range candidates {
		if sanitized := sanitizeUsername(candidate); sanitized != "" && !strings.EqualFold(sanitized, "guest") {
			return sanitized
		}
	}
	return "oidc-" + shortSubject(subject)
}

func sanitizeUsername(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "._-")
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}

func shortSubject(subject string) string {
	sanitized := sanitizeUsername(subject)
	if sanitized == "" {
		return "user"
	}
	if len(sanitized) > 8 {
		sanitized = sanitized[:8]
	}
	return sanitized
}

func claimString(claims map[string]interface{}, key string) string {
	if v, ok := claims[key].(string); ok {
		return v
	}
	return ""
}

func claimBool(claims map[string]interface{}, key string) bool {
	if v, ok := claims[key].(bool); ok {
		return v
	}
	return false
}

func claimContains(value interface{}, wanted []string) bool {
	switch v := value.(type) {
	case string:
		for _, w := range wanted {
			if v == w {
				return true
			}
		}
	case []interface{}:
		for _, item := range v {
			if s, ok := item.(string); ok {
				for _, w := range wanted {
					if s == w {
						return true
					}
				}
			}
		}
	}
	return false
}

// IssueCode stores a single-use, short-lived handoff code for a
// completed OIDC login. The callback redirects to the frontend with
// only this code; the fyom session token itself never appears in a
// URL.
func (s *OIDCService) IssueCode(token string, user *model.User) string {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	code := hex.EncodeToString(raw)
	cp := *user
	cp.Password = ""

	s.codesMu.Lock()
	defer s.codesMu.Unlock()
	now := time.Now()
	for k, e := range s.codes {
		if now.After(e.expires) {
			delete(s.codes, k)
		}
	}
	s.codes[code] = oidcCodeEntry{token: token, user: cp, expires: now.Add(oidcCodeTTL)}
	return code
}

// RedeemCode consumes a one-time handoff code.
func (s *OIDCService) RedeemCode(code string) (string, *model.User, error) {
	s.codesMu.Lock()
	entry, ok := s.codes[code]
	if ok {
		delete(s.codes, code)
	}
	s.codesMu.Unlock()
	if !ok || time.Now().After(entry.expires) {
		return "", nil, fmt.Errorf("invalid or expired oidc code")
	}
	user := entry.user
	return entry.token, &user, nil
}
