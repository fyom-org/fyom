package handler

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/fyom-org/fyom/internal/middleware"
	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

type adminUserFixture struct {
	router     http.Handler
	users      *repository.UserRepository
	libPerms   *repository.LibraryPermissionRepository
	adminToken string
	userToken  string
}

func setupAdminUserRouter(t *testing.T) adminUserFixture {
	t.Helper()
	db, err := repository.Open(filepath.Join(t.TempDir(), "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	users := repository.NewUserRepository(db)
	libPerms := repository.NewLibraryPermissionRepository(db)
	libRepo := repository.NewLibraryRepository(db)
	require.NoError(t, libRepo.Create(t.Context(), &model.Library{
		ID: "lib-1", Name: "Movies", Type: "movie", ProviderID: "local",
		SourcePath: "/tmp/movies", MetadataSource: "nfo",
	}))
	seed := func(id, username, role string, disabled bool) {
		hash, hashErr := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.MinCost)
		require.NoError(t, hashErr)
		require.NoError(t, users.Create(t.Context(), &model.User{
			ID: id, Username: username, Password: string(hash), Role: role, Disabled: disabled,
		}))
	}
	seed("admin-1", "alice", model.RoleAdmin, false)
	seed("admin-2", "carol", model.RoleAdmin, false)
	seed("user-1", "bob", model.RoleUser, false)
	require.NoError(t, users.EnsureGuest(t.Context()))

	adminUsers := NewAdminUserHandler(users, libPerms)
	r := chi.NewRouter()
	r.Use(middleware.ErrorHandler())
	r.Route("/api/v1/admin", func(r chi.Router) {
		r.Use(middleware.AuthMiddlewareWithUserRepo("test-secret", users))
		r.Use(middleware.RequireAdmin)
		r.Get("/users", adminUsers.List)
		r.Post("/users", adminUsers.Create)
		r.Put("/users/{id}", adminUsers.Update)
		r.Put("/users/{id}/password", adminUsers.ResetPassword)
		r.Delete("/users/{id}", adminUsers.Delete)
	})

	return adminUserFixture{
		router:     r,
		users:      users,
		libPerms:   libPerms,
		adminToken: makeTokenForUser("test-secret", "admin-1", "alice", "admin"),
		userToken:  makeTokenForUser("test-secret", "user-1", "bob", "user"),
	}
}

func decodeAdminUser(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &envelope))
	return envelope.Data
}

func decodeAdminUsers(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var envelope struct {
		Data []map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &envelope))
	return envelope.Data
}

func TestAdminUsersListRequiresAdminAndOmitsSecrets(t *testing.T) {
	fx := setupAdminUserRouter(t)

	rec := doReq(t, fx.router, http.MethodGet, "/api/v1/admin/users", fx.userToken, "")
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())

	rec = doReq(t, fx.router, http.MethodGet, "/api/v1/admin/users", fx.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotContains(t, rec.Body.String(), "secret123")
	require.NotContains(t, rec.Body.String(), `"password"`)

	users := decodeAdminUsers(t, rec.Body.Bytes())
	require.Len(t, users, 4)
	byName := map[string]map[string]any{}
	for _, u := range users {
		byName[u["username"].(string)] = u
	}
	require.Equal(t, true, byName["alice"]["current"])
	require.Equal(t, false, byName["bob"]["current"])
	require.Equal(t, "guest", byName["guest"]["role"])
}

func TestAdminUsersCreate(t *testing.T) {
	fx := setupAdminUserRouter(t)

	rec := doReq(t, fx.router, http.MethodPost, "/api/v1/admin/users", fx.adminToken,
		`{"username":"dave","password":"secret123","role":"user"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	created := decodeAdminUser(t, rec.Body.Bytes())
	require.Equal(t, "dave", created["username"])
	require.Equal(t, "user", created["role"])
	require.NotContains(t, rec.Body.String(), "secret123")

	granted, err := fx.users.GetByID(t.Context(), created["id"].(string))
	require.NoError(t, err)
	require.NotNil(t, granted)
	require.NotEqual(t, "secret123", granted.Password)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(granted.Password), []byte("secret123")))

	canView, err := fx.libPerms.CanViewLibrary(t.Context(), granted.ID, "lib-1")
	require.NoError(t, err)
	require.True(t, canView, "new users inherit the same default library grants as registration")

	// Duplicate username is a conflict.
	rec = doReq(t, fx.router, http.MethodPost, "/api/v1/admin/users", fx.adminToken,
		`{"username":"dave","password":"secret123","role":"user"}`)
	require.Equal(t, http.StatusConflict, rec.Code)

	// Invalid roles and short passwords are rejected.
	rec = doReq(t, fx.router, http.MethodPost, "/api/v1/admin/users", fx.adminToken,
		`{"username":"erin","password":"secret123","role":"owner"}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	rec = doReq(t, fx.router, http.MethodPost, "/api/v1/admin/users", fx.adminToken,
		`{"username":"erin","password":"short","role":"user"}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestAdminUsersUpdatesProtectSelfAndGuest(t *testing.T) {
	fx := setupAdminUserRouter(t)

	// Self demotion and self-disable are rejected.
	rec := doReq(t, fx.router, http.MethodPut, "/api/v1/admin/users/admin-1", fx.adminToken,
		`{"role":"user","disabled":false}`)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	rec = doReq(t, fx.router, http.MethodPut, "/api/v1/admin/users/admin-1", fx.adminToken,
		`{"role":"admin","disabled":true}`)
	require.Equal(t, http.StatusConflict, rec.Code)

	// A regular user can be promoted and then disabled.
	rec = doReq(t, fx.router, http.MethodPut, "/api/v1/admin/users/user-1", fx.adminToken,
		`{"role":"user","disabled":true}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, true, decodeAdminUser(t, rec.Body.Bytes())["disabled"])

	// Disabled users are rejected by the auth middleware immediately.
	rec = doReq(t, fx.router, http.MethodGet, "/api/v1/admin/users", fx.userToken, "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	guest, err := fx.users.GetGuest(t.Context())
	require.NoError(t, err)
	require.NotNil(t, guest)
	rec = doReq(t, fx.router, http.MethodPut, "/api/v1/admin/users/"+guest.ID, fx.adminToken,
		`{"role":"user","disabled":false}`)
	require.Equal(t, http.StatusForbidden, rec.Code)
	rec = doReq(t, fx.router, http.MethodDelete, "/api/v1/admin/users/"+guest.ID, fx.adminToken, "")
	require.Equal(t, http.StatusForbidden, rec.Code)
}

func TestAdminUsersResetPasswordAndDelete(t *testing.T) {
	fx := setupAdminUserRouter(t)

	rec := doReq(t, fx.router, http.MethodPut, "/api/v1/admin/users/user-1/password", fx.adminToken,
		`{"password":"newsecret123"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	resetUser, err := fx.users.GetByID(t.Context(), "user-1")
	require.NoError(t, err)
	require.NotNil(t, resetUser)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(resetUser.Password), []byte("newsecret123")))
	require.Equal(t, "user-1", decodeAdminUser(t, rec.Body.Bytes())["id"])

	// The current admin must use the profile flow, which requires the
	// old password, rather than the admin reset endpoint.
	rec = doReq(t, fx.router, http.MethodPut, "/api/v1/admin/users/admin-1/password", fx.adminToken,
		`{"password":"newsecret123"}`)
	require.Equal(t, http.StatusConflict, rec.Code)

	// An OIDC-linked account does not expose password reset.
	require.NoError(t, fx.users.SetOIDCIdentity(t.Context(), "user-1", "https://issuer", "subject"))
	rec = doReq(t, fx.router, http.MethodPut, "/api/v1/admin/users/user-1/password", fx.adminToken,
		`{"password":"anothersecret"}`)
	require.Equal(t, http.StatusForbidden, rec.Code)

	rec = doReq(t, fx.router, http.MethodDelete, "/api/v1/admin/users/user-1", fx.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	deleted, err := fx.users.GetByID(t.Context(), "user-1")
	require.NoError(t, err)
	require.Nil(t, deleted)
}
