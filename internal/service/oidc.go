package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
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
	cfg      config.OIDC
	auth     *AuthService
	userRepo *repository.UserRepository

	mu          sync.Mutex
	provider    *oidc.Provider
	oauth2Cfg   *oauth2.Config
	providerErr error
	providerOK  bool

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

func NewOIDCService(cfg config.OIDC, auth *AuthService, userRepo *repository.UserRepository) *OIDCService {
	return &OIDCService{
		cfg:      cfg,
		auth:     auth,
		userRepo: userRepo,
		codes:    make(map[string]oidcCodeEntry),
	}
}

// Enabled reports whether OIDC login is configured. A partially
// configured OIDC section (enabled without issuer/client) is treated
// as disabled rather than failing startup.
func (s *OIDCService) Enabled() bool {
	return s.cfg.Enabled && strings.TrimSpace(s.cfg.Issuer) != "" && strings.TrimSpace(s.cfg.ClientID) != ""
}

// DisplayName returns the configured login button label.
func (s *OIDCService) DisplayName() string {
	if strings.TrimSpace(s.cfg.DisplayName) != "" {
		return s.cfg.DisplayName
	}
	return "SSO"
}

// Config returns the OIDC configuration (for redirect URI resolution).
func (s *OIDCService) Config() config.OIDC {
	return s.cfg
}

func (s *OIDCService) scopes() []string {
	if len(s.cfg.Scopes) > 0 {
		return s.cfg.Scopes
	}
	return []string{oidc.ScopeOpenID, "profile", "email"}
}

// ensureProvider lazily performs OIDC discovery and caches the
// provider/config. The discovery result (or its error) is cached
// for the process lifetime.
func (s *OIDCService) ensureProvider(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.providerOK {
		return s.provider, s.oauth2Cfg, nil
	}
	if s.providerErr != nil {
		return nil, nil, s.providerErr
	}
	provider, err := oidc.NewProvider(ctx, s.cfg.Issuer)
	if err != nil {
		s.providerErr = fmt.Errorf("oidc discovery: %w", err)
		return nil, nil, s.providerErr
	}
	s.provider = provider
	s.oauth2Cfg = &oauth2.Config{
		ClientID:     s.cfg.ClientID,
		ClientSecret: s.cfg.ClientSecret,
		Endpoint:     provider.Endpoint(),
		Scopes:       s.scopes(),
	}
	s.providerOK = true
	return s.provider, s.oauth2Cfg, nil
}

// AuthorizationURL builds the IdP authorize URL for the login
// redirect, binding state, nonce and PKCE challenge.
func (s *OIDCService) AuthorizationURL(ctx context.Context, redirectURI, state, nonce, verifier string) (string, error) {
	_, oauthCfg, err := s.ensureProvider(ctx)
	if err != nil {
		return "", err
	}
	cfg := *oauthCfg
	cfg.RedirectURL = redirectURI
	return cfg.AuthCodeURL(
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
	provider, oauthCfg, err := s.ensureProvider(ctx)
	if err != nil {
		return "", nil, err
	}
	cfg := *oauthCfg
	cfg.RedirectURL = redirectURI

	oauthToken, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", nil, fmt.Errorf("oidc code exchange: %w", err)
	}
	rawIDToken, ok := oauthToken.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return "", nil, fmt.Errorf("oidc exchange: no id_token in token response")
	}

	verifierOIDC := provider.Verifier(&oidc.Config{ClientID: s.cfg.ClientID})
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

	if s.cfg.LinkByVerifiedEmail {
		if email := claimString(claims, "email"); email != "" && claimBool(claims, "email_verified") {
			if existing, lookupErr := s.userRepo.GetByUsername(ctx, email); lookupErr == nil && existing != nil {
				if err := s.userRepo.SetOIDCIdentity(ctx, existing.ID, issuer, subject); err != nil {
					return "", nil, fmt.Errorf("link oidc identity: %w", err)
				}
				slog.Info("oidc identity linked by verified email", "user_id", existing.ID, "issuer", issuer)
				return s.finishLogin(existing)
			}
		}
	}

	if !s.cfg.AutoRegister {
		return "", nil, fmt.Errorf("oidc auto-registration is disabled")
	}

	user, err = s.provisionUser(ctx, issuer, subject, claims)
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

func (s *OIDCService) provisionUser(ctx context.Context, issuer, subject string, claims map[string]interface{}) (*model.User, error) {
	username := s.deriveUsername(claims, subject)
	role := s.determineRole(ctx, claims)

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

func (s *OIDCService) determineRole(ctx context.Context, claims map[string]interface{}) string {
	if s.cfg.AdminClaim != "" && len(s.cfg.AdminValues) > 0 && claimContains(claims[s.cfg.AdminClaim], s.cfg.AdminValues) {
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
func (s *OIDCService) deriveUsername(claims map[string]interface{}, subject string) string {
	candidates := []string{}
	if s.cfg.UsernameClaim != "" {
		candidates = append(candidates, claimString(claims, s.cfg.UsernameClaim))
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
		if sanitized := sanitizeUsername(candidate); sanitized != "" {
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
