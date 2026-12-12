// Package middleware provides HTTP middleware for the fyom server.
package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/pkg/errors"
	"github.com/fyom/fyom/pkg/response"
	"github.com/golang-jwt/jwt/v5"
	"net/http"
)

type contextKey string

const (
	keyUserID   contextKey = "user_id"
	keyUsername contextKey = "username"
	keyRole     contextKey = "role"
)

// GetUserID returns the user_id from the request context.
func GetUserID(r *http.Request) interface{} {
	return r.Context().Value(keyUserID)
}

// GetUsername returns the username from the request context.
func GetUsername(r *http.Request) interface{} {
	return r.Context().Value(keyUsername)
}

// GetRole returns the role from the request context.
func GetRole(r *http.Request) interface{} {
	return r.Context().Value(keyRole)
}

// AuthMiddleware validates JWT tokens from the Authorization header.
// Deprecated: use AuthMiddlewareWithUserRepo for protected routes that must reject deleted/downgraded users.
func AuthMiddleware(jwtSecret string) func(http.Handler) http.Handler {
	return AuthMiddlewareWithUserRepo(jwtSecret, nil)
}

// AuthMiddlewareWithUserRepo validates JWT tokens and rehydrates the user from the current DB.
// Protected handlers should use this form so deleted/downgraded users are rejected immediately.
func AuthMiddlewareWithUserRepo(jwtSecret string, userRepo *repository.UserRepository) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				if userRepo != nil {
					if guest, gerr := userRepo.GetGuest(r.Context()); gerr == nil && guest != nil {
						if guest.Disabled {
							slog.Warn("auth_rejected", "reason", "guest_disabled", "path", r.URL.Path)
						} else {
							ctx := context.WithValue(r.Context(), keyUserID, guest.ID)
							ctx = context.WithValue(ctx, keyUsername, guest.Username)
							ctx = context.WithValue(ctx, keyRole, guest.Role)
							next.ServeHTTP(w, r.WithContext(ctx))
							return
						}
					}
				}
				slog.Warn("auth_rejected", "reason", "missing_auth_header", "path", r.URL.Path)
				response.ErrorCode(w, http.StatusUnauthorized, errors.CodeMissingAuthHeader, "")
				return
			}

			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				slog.Warn("auth_rejected", "reason", "invalid_auth_header", "path", r.URL.Path)
				response.ErrorCode(w, http.StatusUnauthorized, errors.CodeInvalidAuthHeader, "")
				return
			}

			claims, err := parseAndValidateToken(parts[1], jwtSecret)
			if err != nil {
				slog.Warn("auth_rejected", "reason", "token_invalid", "path", r.URL.Path, "error", err)
				response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, err.Error())
				return
			}

			userID, _ := claims["sub"].(string)
			if userID == "" {
				slog.Warn("auth_rejected", "reason", "token_missing_subject", "path", r.URL.Path)
				response.ErrorCode(w, http.StatusUnauthorized, errors.CodeTokenMissingSubject, "")
				return
			}

			if userRepo != nil {
				user, err := userRepo.GetByID(r.Context(), userID)
				if err != nil || user == nil {
					reason := "user_not_found"
					if err != nil {
						reason = "user_lookup_failed"
					}
					attrs := []any{"reason", reason, "path", r.URL.Path}
					if err != nil {
						attrs = append(attrs, "error", err)
					}
					slog.Warn("auth_rejected", attrs...)
					response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, "")
					return
				}
				if user.Disabled {
					slog.Warn("auth_rejected", "reason", "user_disabled", "path", r.URL.Path, "user_id", user.ID)
					response.ErrorCode(w, http.StatusUnauthorized, errors.CodeUnauthorized, "")
					return
				}
				ctx := context.WithValue(r.Context(), keyUserID, user.ID)
				ctx = context.WithValue(ctx, keyUsername, user.Username)
				ctx = context.WithValue(ctx, keyRole, user.Role)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			ctx := context.WithValue(r.Context(), keyUserID, claims["sub"])
			ctx = context.WithValue(ctx, keyUsername, claims["username"])
			ctx = context.WithValue(ctx, keyRole, claims["role"])
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAdmin is a middleware that rejects requests from non-admin users.
// Must be used after AuthMiddleware so that the role is already in the context.
func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawRole := GetRole(r)
		roleStr, ok := rawRole.(string)
		if !ok {
			roleStr = fmt.Sprintf("%v", rawRole)
		}
		if roleStr != "admin" {
			slog.Warn("rbac_rejected", "role", roleStr, "path", r.URL.Path)
			response.ErrorCode(w, http.StatusForbidden, errors.CodeAdminRoleRequired, "")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireNotGuest rejects write operations for the guest account.
// Must be used after AuthMiddleware on user-group write routes: the
// guest is a read-only browsing identity.
func RequireNotGuest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if GetRole(r) == "guest" {
			slog.Warn("rbac_rejected", "reason", "guest_write", "path", r.URL.Path)
			response.ErrorCode(w, http.StatusForbidden, errors.CodeForbidden, "")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// parseAndValidateToken parses a JWT string and returns its claims.
func parseAndValidateToken(tokenString string, secret string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{"HS256", "HS384", "HS512"}))

	if err != nil {
		return nil, fmt.Errorf("invalid or expired token")
	}

	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("invalid token claims")
	}

	if exp, ok := claims["exp"].(float64); ok {
		if time.Now().Unix() > int64(exp) {
			return nil, fmt.Errorf("token expired")
		}
	}

	if _, ok := claims["sub"]; !ok {
		return nil, fmt.Errorf("token missing subject claim")
	}

	return claims, nil
}
