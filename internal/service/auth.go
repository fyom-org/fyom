// Package service implements the business logic layer for fyom.
package service

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/pkg/errors"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// AuthService handles authentication business logic.
type AuthService struct {
	userRepo    *repository.UserRepository
	libPermRepo *repository.LibraryPermissionRepository
	jwtSecret   string
	tokenTTL    time.Duration
}

// NewAuthService creates a new AuthService.
func NewAuthService(userRepo *repository.UserRepository, libPermRepo *repository.LibraryPermissionRepository, jwtSecret string, tokenTTLHours int) *AuthService {
	return &AuthService{
		userRepo:    userRepo,
		libPermRepo: libPermRepo,
		jwtSecret:   jwtSecret,
		tokenTTL:    time.Duration(tokenTTLHours) * time.Hour,
	}
}

func bytesToStr(b []byte) string {
	return string(b)
}

// Register creates a new user with a bcrypt-hashed password.
// The first user (count == 0) is automatically assigned the "admin" role.
func (s *AuthService) Register(ctx context.Context, username, password string) (*model.User, error) {
	if username == "" || password == "" {
		return nil, errors.Wrap(nil, errors.ErrValidation)
	}

	if strings.EqualFold(strings.TrimSpace(username), "guest") {
		return nil, errors.Wrap(nil, errors.ErrValidation)
	}

	// Check if user already exists
	existing, err := s.userRepo.GetByUsername(ctx, username)
	if err != nil {
		return nil, errors.Wrap(err, errors.ErrInternal)
	}
	if existing != nil {
		return nil, errors.Wrap(nil, errors.ErrConflict)
	}

	// Determine role: first user becomes admin
	count, err := s.userRepo.Count(ctx)
	if err != nil {
		return nil, errors.Wrap(err, errors.ErrInternal)
	}
	role := "user"
	if count == 0 {
		role = "admin"
	}

	// Hash password with bcrypt
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, errors.Wrap(err, errors.ErrInternal)
	}

	return s.createUserWithRole(ctx, username, hashedBytes, role)
}

// createUserWithRole stores a new user with a pre-hashed password and explicit role.
func (s *AuthService) createUserWithRole(ctx context.Context, username string, hashedBytes []byte, role string) (*model.User, error) {
	user := &model.User{
		Username: username,
		Role:     role,
	}
	user.Password = bytesToStr(hashedBytes)

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, errors.Wrap(err, errors.ErrInternal)
	}

	// Auto-grant access to all existing libraries.
	if s.libPermRepo != nil {
		_ = s.libPermRepo.GrantAllLibraries(ctx, user.ID)
	}

	user.Password = ""
	return user, nil
}

// Login validates credentials and returns a JWT token string and the user.
func (s *AuthService) Login(ctx context.Context, username, password string) (string, *model.User, error) {
	user, err := s.userRepo.GetByUsername(ctx, username)
	if err != nil {
		return "", nil, errors.Wrap(err, errors.ErrInternal)
	}
	if user == nil {
		return "", nil, errors.NewWithCode(http.StatusUnauthorized, errors.CodeInvalidCredentials, "")
	}

	if user.Disabled || user.Role == "guest" {
		return "", nil, errors.NewWithCode(http.StatusUnauthorized, errors.CodeInvalidCredentials, "")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return "", nil, errors.NewWithCode(http.StatusUnauthorized, errors.CodeInvalidCredentials, "")
	}

	tokenString, err := s.issueToken(user)
	if err != nil {
		return "", nil, err
	}

	// Never return the password hash
	user.Password = ""
	return tokenString, user, nil
}

// issueToken mints the HS256 session JWT shared by password login
// and OIDC login. Claims are revalidated against the DB on every
// request by the auth middleware.
func (s *AuthService) issueToken(user *model.User) (string, error) {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":      user.ID,
		"username": user.Username,
		"role":     user.Role,
		"iat":      now.Unix(),
		"exp":      now.Add(s.tokenTTL).Unix(),
	})

	tokenString, err := token.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return "", errors.Wrap(err, errors.ErrInternal)
	}
	return tokenString, nil
}

// IssueToken mints a session token for an already-authenticated user.
func (s *AuthService) IssueToken(user *model.User) (string, error) {
	return s.issueToken(user)
}

// GetUserByID returns a user by ID (includes password hash for internal use).
func (s *AuthService) GetUserByID(ctx context.Context, id string) (*model.User, error) {
	return s.userRepo.GetByID(ctx, id)
}

// GetUserByUsername returns a user by username.
func (s *AuthService) GetUserByUsername(ctx context.Context, username string) (*model.User, error) {
	return s.userRepo.GetByUsername(ctx, username)
}

// UpdatePassword updates a user's password hash.
func (s *AuthService) UpdatePassword(ctx context.Context, id, hashedPassword string) error {
	return s.userRepo.UpdatePassword(ctx, id, hashedPassword)
}
