package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/fyom/fyom/internal/config"
	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
)

// fakeIdP serves discovery, JWKS and a token endpoint issuing
// RS256 ID tokens signed with a throwaway key.
type fakeIdP struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	claims map[string]interface{}
	nonce  string
}

func newFakeIdP(t *testing.T, claims map[string]interface{}) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	f := &fakeIdP{key: key, claims: claims, nonce: "test-nonce"}

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	f.server = srv
	t.Cleanup(srv.Close)

	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]interface{}{
			"issuer":                                srv.URL,
			"authorization_endpoint":                srv.URL + "/authorize",
			"token_endpoint":                        srv.URL + "/token",
			"jwks_uri":                              srv.URL + "/jwks",
			"userinfo_endpoint":                     srv.URL + "/userinfo",
			"subject_types_supported":               []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
			"response_types_supported":              []string{"code"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		pub := key.Public().(*rsa.PublicKey)
		writeJSON(t, w, map[string]interface{}{
			"keys": []interface{}{map[string]interface{}{
				"kty": "RSA",
				"kid": "test-key",
				"use": "sig",
				"alg": "RS256",
				"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
			}},
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		claims := jwt.MapClaims{
			"iss":   srv.URL,
			"aud":   "fyom",
			"exp":   now.Add(time.Hour).Unix(),
			"iat":   now.Unix(),
			"nonce": f.nonce,
		}
		for k, v := range f.claims {
			claims[k] = v
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		tok.Header["kid"] = "test-key"
		signed, err := tok.SignedString(key)
		if err != nil {
			t.Errorf("sign id_token: %v", err)
			return
		}
		writeJSON(t, w, map[string]interface{}{
			"access_token": "fake-access",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"id_token":     signed,
		})
	})
	return f
}

func writeJSON(t *testing.T, w http.ResponseWriter, v interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encode json: %v", err)
	}
}

func setupOIDCService(t *testing.T, idp *fakeIdP, mutate func(*config.OIDC)) (*OIDCService, *repository.UserRepository) {
	t.Helper()
	db := openImporterTestDB(t)
	userRepo := repository.NewUserRepository(db)
	authSvc := NewAuthService(userRepo, nil, "test-secret", 24)
	cfg := config.OIDC{
		Enabled:       true,
		Issuer:        idp.server.URL,
		ClientID:      "fyom",
		ClientSecret:  "secret",
		AutoRegister:  true,
		UsernameClaim: "preferred_username",
	}
	if mutate != nil {
		mutate(&cfg)
	}
	return NewOIDCService(cfg, authSvc, userRepo, nil), userRepo
}

func exchange(t *testing.T, svc *OIDCService) (string, *model.User) {
	t.Helper()
	token, user, err := svc.Exchange(context.Background(), "fake-code", "test-verifier", "test-nonce", "http://localhost:27402/api/v1/auth/oidc/callback")
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.NotNil(t, user)
	return token, user
}

func seedOwner(t *testing.T, userRepo *repository.UserRepository) {
	t.Helper()
	require.NoError(t, userRepo.Create(context.Background(), &model.User{
		ID: "owner", Username: "owner", Password: "x", Role: "admin",
	}))
}

func TestOIDCProvisionNewUser(t *testing.T) {
	idp := newFakeIdP(t, map[string]interface{}{
		"sub":                "sub-1",
		"preferred_username": "oidcuser",
		"email":              "oidcuser@example.com",
		"email_verified":     true,
	})
	svc, userRepo := setupOIDCService(t, idp, nil)
	seedOwner(t, userRepo)

	_, user := exchange(t, svc)
	require.Equal(t, "oidcuser", user.Username)
	require.Equal(t, "user", user.Role)

	bySubject, err := userRepo.GetByOIDCSubject(context.Background(), idp.server.URL, "sub-1")
	require.NoError(t, err)
	require.NotNil(t, bySubject)
	require.Equal(t, user.ID, bySubject.ID)
}

func TestOIDCReturningUser(t *testing.T) {
	idp := newFakeIdP(t, map[string]interface{}{
		"sub":                "sub-1",
		"preferred_username": "oidcuser",
	})
	svc, userRepo := setupOIDCService(t, idp, nil)
	seedOwner(t, userRepo)

	_, first := exchange(t, svc)
	idp.claims["preferred_username"] = "renamed"
	_, second := exchange(t, svc)

	require.Equal(t, first.ID, second.ID)
	require.Equal(t, "oidcuser", second.Username)
}

func TestOIDCFirstUserAdmin(t *testing.T) {
	idp := newFakeIdP(t, map[string]interface{}{
		"sub":                "sub-first",
		"preferred_username": "firstuser",
	})
	svc, _ := setupOIDCService(t, idp, nil)

	_, user := exchange(t, svc)
	require.Equal(t, "admin", user.Role)
}

func TestOIDCAdminClaimMapping(t *testing.T) {
	idp := newFakeIdP(t, map[string]interface{}{
		"sub":                "sub-admin",
		"preferred_username": "groupadmin",
		"groups":             []interface{}{"users", "fyom-admins"},
	})
	svc, userRepo := setupOIDCService(t, idp, func(cfg *config.OIDC) {
		cfg.AdminClaim = "groups"
		cfg.AdminValues = []string{"fyom-admins"}
	})
	seedOwner(t, userRepo)

	_, user := exchange(t, svc)
	require.Equal(t, "admin", user.Role)
}

func TestOIDCAutoRegisterDisabled(t *testing.T) {
	idp := newFakeIdP(t, map[string]interface{}{
		"sub":                "sub-denied",
		"preferred_username": "denieduser",
	})
	svc, userRepo := setupOIDCService(t, idp, func(cfg *config.OIDC) {
		cfg.AutoRegister = false
	})
	seedOwner(t, userRepo)

	_, _, err := svc.Exchange(context.Background(), "fake-code", "test-verifier", "test-nonce", "http://localhost:27402/api/v1/auth/oidc/callback")
	require.Error(t, err)
}

func TestOIDCLinkByVerifiedEmail(t *testing.T) {
	idp := newFakeIdP(t, map[string]interface{}{
		"sub":            "sub-9",
		"email":          "person@example.com",
		"email_verified": true,
	})

	t.Run("linking enabled attaches to existing user", func(t *testing.T) {
		svc, userRepo := setupOIDCService(t, idp, func(cfg *config.OIDC) {
			cfg.LinkByVerifiedEmail = true
		})
		require.NoError(t, userRepo.Create(context.Background(), &model.User{
			ID: "existing", Username: "person@example.com", Password: "x", Role: "user",
		}))

		_, user := exchange(t, svc)
		require.Equal(t, "existing", user.ID)
	})

	t.Run("linking disabled provisions a new user", func(t *testing.T) {
		svc, userRepo := setupOIDCService(t, idp, nil)
		require.NoError(t, userRepo.Create(context.Background(), &model.User{
			ID: "existing", Username: "person@example.com", Password: "x", Role: "user",
		}))

		_, user := exchange(t, svc)
		require.NotEqual(t, "existing", user.ID)
		require.Equal(t, "person", user.Username)
	})
}

func TestOIDCNonceMismatchRejected(t *testing.T) {
	idp := newFakeIdP(t, map[string]interface{}{
		"sub":                "sub-nonce",
		"preferred_username": "nonceuser",
	})
	idp.nonce = "other-nonce"
	svc, _ := setupOIDCService(t, idp, nil)

	_, _, err := svc.Exchange(context.Background(), "fake-code", "test-verifier", "test-nonce", "http://localhost:27402/api/v1/auth/oidc/callback")
	require.Error(t, err)
	require.Contains(t, err.Error(), "nonce")
}

func TestOIDCRedeemCodeOneTime(t *testing.T) {
	idp := newFakeIdP(t, map[string]interface{}{"sub": "sub-code"})
	svc, _ := setupOIDCService(t, idp, nil)

	code := svc.IssueCode("tok-1", &model.User{ID: "u1", Username: "x", Password: "hash"})
	require.NotEmpty(t, code)

	token, user, err := svc.RedeemCode(code)
	require.NoError(t, err)
	require.Equal(t, "tok-1", token)
	require.Equal(t, "u1", user.ID)
	require.Empty(t, user.Password)

	_, _, err = svc.RedeemCode(code)
	require.Error(t, err)
}

func TestOIDCResolvePrecedence(t *testing.T) {
	idp := newFakeIdP(t, map[string]interface{}{"sub": "sub-resolve"})
	db := openImporterTestDB(t)
	userRepo := repository.NewUserRepository(db)
	settingRepo := repository.NewSystemSettingRepository(db)
	authSvc := NewAuthService(userRepo, nil, "test-secret", 24)
	ctx := context.Background()

	require.NoError(t, settingRepo.SetSetting(ctx, "oidc_enabled", "true"))
	require.NoError(t, settingRepo.SetSetting(ctx, "oidc_issuer", idp.server.URL))
	require.NoError(t, settingRepo.SetSetting(ctx, "oidc_client_id", "fyom"))
	require.NoError(t, settingRepo.SetSetting(ctx, "oidc_client_secret", "db-secret"))
	require.NoError(t, settingRepo.SetSetting(ctx, "oidc_auto_register", "false"))

	svc := NewOIDCService(config.OIDC{
		Issuer:   "https://file-issuer.example",
		ClientID: "file-client",
	}, authSvc, userRepo, settingRepo)
	cfg, enabled := svc.EffectiveConfig(ctx)
	require.True(t, enabled)
	require.Equal(t, idp.server.URL, cfg.Issuer)
	require.Equal(t, "fyom", cfg.ClientID)
	require.Equal(t, "db-secret", cfg.ClientSecret)
	require.False(t, cfg.AutoRegister)

	t.Setenv("FYOM_AUTH_OIDC_ISSUER", "https://env-issuer.example")
	require.Equal(t, "https://env-issuer.example", svc.Resolve(ctx).Issuer)

	svc2 := NewOIDCService(config.OIDC{
		Enabled: true, Issuer: idp.server.URL, ClientID: "fyom", ClientSecret: "file-secret",
	}, authSvc, userRepo, settingRepo)
	require.Equal(t, "file-secret", svc2.Resolve(ctx).ClientSecret)
}
