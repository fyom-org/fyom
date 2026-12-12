package handler

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/fyom/fyom/internal/config"
	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/internal/service"
)

// fakeIdPForHandler mirrors the service-level fake but also serves
// /authorize, capturing the nonce so the issued ID token echoes it.
type fakeIdPForHandler struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	nonce  string
}

func newFakeIdPForHandler(t *testing.T) *fakeIdPForHandler {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	f := &fakeIdPForHandler{key: key}

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	f.server = srv
	t.Cleanup(srv.Close)

	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeHandlerJSON(t, w, map[string]interface{}{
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
		writeHandlerJSON(t, w, map[string]interface{}{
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
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		f.nonce = r.URL.Query().Get("nonce")
		redirectURI := r.URL.Query().Get("redirect_uri")
		state := r.URL.Query().Get("state")
		target, err := url.Parse(redirectURI)
		if err != nil {
			t.Errorf("parse redirect_uri: %v", err)
			return
		}
		q := target.Query()
		q.Set("code", "fake-code")
		q.Set("state", state)
		target.RawQuery = q.Encode()
		http.Redirect(w, r, target.String(), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		claims := jwt.MapClaims{
			"iss":                srv.URL,
			"aud":                "fyom",
			"sub":                "sub-handler-1",
			"preferred_username": "handleruser",
			"exp":                now.Add(time.Hour).Unix(),
			"iat":                now.Unix(),
			"nonce":              f.nonce,
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		tok.Header["kid"] = "test-key"
		signed, err := tok.SignedString(key)
		if err != nil {
			t.Errorf("sign id_token: %v", err)
			return
		}
		writeHandlerJSON(t, w, map[string]interface{}{
			"access_token": "fake-access",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"id_token":     signed,
		})
	})
	return f
}

func writeHandlerJSON(t *testing.T, w http.ResponseWriter, v interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encode json: %v", err)
	}
}

func setupOIDCHandlerServer(t *testing.T, idp *fakeIdPForHandler, enabled bool) *httptest.Server {
	t.Helper()
	db, err := repository.Open(filepath.Join(t.TempDir(), "fyom.db"), 0, 0, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	userRepo := repository.NewUserRepository(db)
	authSvc := service.NewAuthService(userRepo, nil, "test-secret", 24)
	cfg := config.OIDC{
		Enabled:       enabled,
		Issuer:        idp.server.URL,
		ClientID:      "fyom",
		ClientSecret:  "secret",
		AutoRegister:  true,
		UsernameClaim: "preferred_username",
	}
	oidcHandler := NewOIDCHandler(service.NewOIDCService(cfg, authSvc, userRepo, nil), 86400)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/oidc/config", oidcHandler.Config)
	mux.HandleFunc("/api/v1/auth/oidc/login", oidcHandler.Login)
	mux.HandleFunc("/api/v1/auth/oidc/callback", oidcHandler.Callback)
	mux.HandleFunc("/api/v1/auth/oidc/exchange", oidcHandler.Exchange)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestOIDCHandlerFullFlow(t *testing.T) {
	idp := newFakeIdPForHandler(t)
	srv := setupOIDCHandlerServer(t, idp, true)

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Path == "/login" {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}

	resp, err := client.Get(srv.URL + "/api/v1/auth/oidc/login")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusFound, resp.StatusCode)
	location := resp.Header.Get("Location")
	require.Contains(t, location, "/login?oidc_code=")
	parsed, err := url.Parse(location)
	require.NoError(t, err)
	code := parsed.Query().Get("oidc_code")
	require.NotEmpty(t, code)

	exchange := func() *http.Response {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/oidc/exchange", strings.NewReader(`{"code":"`+code+`"}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		return res
	}

	res := exchange()
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	var decoded struct {
		Data struct {
			AccessToken string `json:"access_token"`
			User        struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &decoded))
	require.NotEmpty(t, decoded.Data.AccessToken)
	require.Equal(t, "handleruser", decoded.Data.User.Username)

	// One-time code cannot be redeemed twice.
	res2 := exchange()
	defer func() { _ = res2.Body.Close() }()
	require.Equal(t, http.StatusUnauthorized, res2.StatusCode)
}

func TestOIDCHandlerStateMismatchRedirectsWithError(t *testing.T) {
	idp := newFakeIdPForHandler(t)
	srv := setupOIDCHandlerServer(t, idp, true)

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/auth/oidc/callback?state=wrong&code=fake-code", nil)
	require.NoError(t, err)
	req.AddCookie(&http.Cookie{Name: "fyom_oidc_state", Value: "expected-state", Path: "/api/v1/auth/oidc"})
	req.AddCookie(&http.Cookie{Name: "fyom_oidc_verifier", Value: "v", Path: "/api/v1/auth/oidc"})
	req.AddCookie(&http.Cookie{Name: "fyom_oidc_nonce", Value: "n", Path: "/api/v1/auth/oidc"})

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusFound, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Location"), "oidc_error=1")
}

func TestOIDCHandlerDisabled(t *testing.T) {
	idp := newFakeIdPForHandler(t)
	srv := setupOIDCHandlerServer(t, idp, false)

	resp, err := http.Get(srv.URL + "/api/v1/auth/oidc/config")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), `"enabled":false`)

	loginResp, err := http.Get(srv.URL + "/api/v1/auth/oidc/login")
	require.NoError(t, err)
	defer func() { _ = loginResp.Body.Close() }()
	require.Equal(t, http.StatusNotFound, loginResp.StatusCode)
}

func TestAdminSettingsOIDCSecretMasking(t *testing.T) {
	db, err := repository.Open(filepath.Join(t.TempDir(), "fyom.db"), 0, 0, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	settingRepo := repository.NewSystemSettingRepository(db)
	ctx := context.Background()
	require.NoError(t, settingRepo.SetSetting(ctx, "oidc_client_secret", "topsecret"))
	require.NoError(t, settingRepo.SetSetting(ctx, "oidc_enabled", "true"))

	h := &AdminHandler{settingRepo: settingRepo}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings", nil)
	rec := httptest.NewRecorder()
	h.GetSettings(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	require.NotContains(t, body, "topsecret")
	require.NotContains(t, body, `"oidc_client_secret":`)
	require.Contains(t, body, `"oidc_client_secret_configured":"true"`)

	put := func(payload string) int {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.UpdateSettings(rec, req)
		return rec.Code
	}
	require.Equal(t, http.StatusBadRequest, put(`{"oidc_issuer":"not a url"}`))
	require.Equal(t, http.StatusBadRequest, put(`{"oidc_enabled":"yes"}`))
	require.Equal(t, http.StatusBadRequest, put(`{"oidc_unknown_key":"x"}`))

	require.Equal(t, http.StatusNoContent, put(`{"oidc_client_secret":""}`))
	value, err := settingRepo.GetSetting(ctx, "oidc_client_secret")
	require.NoError(t, err)
	require.Equal(t, "topsecret", value)
}

func TestAdminSettingsGuestToggle(t *testing.T) {
	db, err := repository.Open(filepath.Join(t.TempDir(), "fyom.db"), 0, 0, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	settingRepo := repository.NewSystemSettingRepository(db)
	userRepo := repository.NewUserRepository(db)
	ctx := context.Background()
	require.NoError(t, userRepo.EnsureGuest(ctx))

	h := &AdminHandler{settingRepo: settingRepo, userRepo: userRepo}

	get := func() string {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings", nil)
		rec := httptest.NewRecorder()
		h.GetSettings(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		return rec.Body.String()
	}
	put := func(payload string) int {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.UpdateSettings(rec, req)
		return rec.Code
	}

	require.Contains(t, get(), `"guest_enabled":"false"`)
	require.Equal(t, http.StatusNoContent, put(`{"guest_enabled":"true"}`))
	require.Contains(t, get(), `"guest_enabled":"true"`)
	require.Equal(t, http.StatusBadRequest, put(`{"guest_enabled":"yes"}`))

	guest, err := userRepo.GetGuest(ctx)
	require.NoError(t, err)
	require.NotNil(t, guest)
	require.False(t, guest.Disabled)
}
