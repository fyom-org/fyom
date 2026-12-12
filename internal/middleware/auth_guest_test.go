package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupGuestMiddleware(t *testing.T) (*repository.UserRepository, http.Handler) {
	t.Helper()
	db, err := repository.Open(filepath.Join(t.TempDir(), "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	userRepo := repository.NewUserRepository(db)
	require.NoError(t, userRepo.EnsureGuest(context.Background()))
	handler := AuthMiddlewareWithUserRepo("test-secret", userRepo)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role, _ := GetRole(r).(string)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(role))
	}))
	return userRepo, handler
}

func TestGuestAnonymousAccess(t *testing.T) {
	userRepo, handler := setupGuestMiddleware(t)
	ctx := context.Background()
	guest, err := userRepo.GetGuest(ctx)
	require.NoError(t, err)
	require.NotNil(t, guest)

	serve := func(header string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/library", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Guest starts disabled: anonymous requests are rejected.
	assert.Equal(t, http.StatusUnauthorized, serve("").Code)

	// Enabled guest: anonymous requests proceed as guest.
	require.NoError(t, userRepo.SetDisabled(ctx, guest.ID, false))
	rec := serve("")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "guest", rec.Body.String())

	// A bad token never downgrades to guest.
	assert.Equal(t, http.StatusUnauthorized, serve("Bearer not-a-jwt").Code)
}

func TestRequireNotGuest(t *testing.T) {
	handler := RequireNotGuest(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	serve := func(role string) int {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/media/x/progress", nil)
		req = req.WithContext(context.WithValue(req.Context(), keyRole, role))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	assert.Equal(t, http.StatusForbidden, serve("guest"))
	assert.Equal(t, http.StatusOK, serve("user"))
	assert.Equal(t, http.StatusOK, serve("admin"))
}

func TestDisabledUserTokenRejected(t *testing.T) {
	userRepo, handler := setupGuestMiddleware(t)
	ctx := context.Background()
	user := &model.User{Username: "off", Password: "hash", Role: "user", Disabled: true}
	require.NoError(t, userRepo.Create(ctx, user))

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":      user.ID,
		"username": user.Username,
		"role":     "user",
		"exp":      time.Now().Add(time.Hour).Unix(),
	})
	signed, err := token.SignedString([]byte("test-secret"))
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/library", nil)
	req.Header.Set("Authorization", "Bearer "+signed)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
