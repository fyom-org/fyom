package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/fyom/fyom/internal/model"
	"github.com/google/uuid"
)

// UserRepository provides access to users.
type UserRepository struct {
	db *DB
}

// NewUserRepository creates a new UserRepository.
func NewUserRepository(db *DB) *UserRepository {
	return &UserRepository{
		db: db,
	}
}

// GetByUsername finds a user by username.
func (r *UserRepository) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	row := r.db.QueryRowContext(
		ctx,
		`
        SELECT
            id,
            username,
            password,
            role,
            preferred_language,
            created_at,
            updated_at,
            oidc_issuer,
            oidc_subject
        FROM users
        WHERE username = ?
        `,
		username,
	)

	return scanUser(row)
}

// GetByID finds a user by ID.
func (r *UserRepository) GetByID(ctx context.Context, id string) (*model.User, error) {
	row := r.db.QueryRowContext(
		ctx,
		`
        SELECT
            id,
            username,
            password,
            role,
            preferred_language,
            created_at,
            updated_at,
            oidc_issuer,
            oidc_subject
        FROM users
        WHERE id = ?
        `,
		id,
	)

	return scanUser(row)
}

// Create inserts a new user.
func (r *UserRepository) Create(ctx context.Context, u *model.User) error {
	if u == nil {
		return sql.ErrNoRows
	}

	if u.ID == "" {
		u.ID = uuid.New().String()
	}

	if u.Role == "" {
		u.Role = "user"
	}

	now := nowString()

	if u.CreatedAt == "" {
		u.CreatedAt = now
	}

	u.UpdatedAt = now
	var oidcIssuer, oidcSubject sql.NullString
	if u.OIDCIssuer != "" {
		oidcIssuer = sql.NullString{String: u.OIDCIssuer, Valid: true}
	}
	if u.OIDCSubject != "" {
		oidcSubject = sql.NullString{String: u.OIDCSubject, Valid: true}
	}

	_, err := r.db.ExecContext(
		ctx,
		`
        INSERT INTO users (
            id,
            username,
            password,
            role,
            preferred_language,
            created_at,
            updated_at,
            oidc_issuer,
            oidc_subject
        )
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
        `,
		u.ID,
		u.Username,
		u.Password,
		u.Role,
		u.PreferredLanguage,
		u.CreatedAt,
		u.UpdatedAt,
		oidcIssuer,
		oidcSubject,
	)

	return err
}

// Count returns the total number of users.
func (r *UserRepository) Count(ctx context.Context) (int, error) {
	var count int

	err := r.db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM users",
	).Scan(&count)

	return count, err
}

// UpdatePassword updates a user's password hash.
func (r *UserRepository) UpdatePassword(ctx context.Context, id string, hashedPassword string) error {
	_, err := r.db.ExecContext(
		ctx,
		`
        UPDATE users
        SET password = ?,
            updated_at = ?
        WHERE id = ?
        `,
		hashedPassword,
		nowString(),
		id,
	)

	return err
}

// UpdatePreferredLanguage sets the user's preferred UI locale.
//
// An empty string clears the preference, causing locale resolution to fall
// back to system_settings.default_locale → navigator.language → "en".
// Validation of the locale code against SUPPORTED_LOCALES is the handler's
// responsibility (see handler.AuthHandler.UpdatePreferences).
func (r *UserRepository) UpdatePreferredLanguage(ctx context.Context, id string, language string) error {
	_, err := r.db.ExecContext(
		ctx,
		`
        UPDATE users
        SET preferred_language = ?,
            updated_at = ?
        WHERE id = ?
        `,
		language,
		nowString(),
		id,
	)

	return err
}

type userScanner interface {
	Scan(dest ...any) error
}

func scanUser(row userScanner) (*model.User, error) {
	var u model.User
	var oidcIssuer, oidcSubject sql.NullString

	err := row.Scan(
		&u.ID,
		&u.Username,
		&u.Password,
		&u.Role,
		&u.PreferredLanguage,
		&u.CreatedAt,
		&u.UpdatedAt,
		&oidcIssuer,
		&oidcSubject,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}
	u.OIDCIssuer = oidcIssuer.String
	u.OIDCSubject = oidcSubject.String

	return &u, nil
}

func nowString() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// GetByOIDCSubject finds a user linked to an OIDC identity.
func (r *UserRepository) GetByOIDCSubject(ctx context.Context, issuer, subject string) (*model.User, error) {
	row := r.db.QueryRowContext(ctx, `
        SELECT
            id,
            username,
            password,
            role,
            preferred_language,
            created_at,
            updated_at,
            oidc_issuer,
            oidc_subject
        FROM users
        WHERE oidc_issuer = ? AND oidc_subject = ?
        `, issuer, subject)
	return scanUser(row)
}

// SetOIDCIdentity links an OIDC identity to an existing user.
func (r *UserRepository) SetOIDCIdentity(ctx context.Context, userID, issuer, subject string) error {
	_, err := r.db.ExecContext(ctx, `
        UPDATE users
        SET oidc_issuer = ?,
            oidc_subject = ?,
            updated_at = ?
        WHERE id = ?
        `, issuer, subject, nowString(), userID)
	return err
}
