package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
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
            oidc_subject,
            disabled,
            preferred_audio_langs,
            preferred_subtitle_langs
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
            oidc_subject,
            disabled,
            preferred_audio_langs,
            preferred_subtitle_langs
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
            oidc_subject,
            disabled,
            preferred_audio_langs,
            preferred_subtitle_langs
        )
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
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
		boolToInt(u.Disabled),
		u.PreferredAudioLangs,
		u.PreferredSubtitleLangs,
	)

	return err
}

// Count returns the number of non-guest users. The singleton guest
// row is excluded so first-run semantics (first user is admin,
// system initialized) only count real accounts.
func (r *UserRepository) Count(ctx context.Context) (int, error) {
	var count int

	err := r.db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM users WHERE role <> 'guest'",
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

// UpdatePreferredAudioLangs sets the user's preferred audio languages
// as a canonical comma-separated ISO primary-subtag list; empty
// clears the preference. Validation is the handler's responsibility.
func (r *UserRepository) UpdatePreferredAudioLangs(ctx context.Context, id string, langs string) error {
	_, err := r.db.ExecContext(
		ctx,
		`
        UPDATE users
        SET preferred_audio_langs = ?,
            updated_at = ?
        WHERE id = ?
        `,
		langs,
		nowString(),
		id,
	)
	return err
}

// UpdatePreferredSubtitleLangs sets the user's preferred subtitle
// languages as a canonical comma-separated ISO primary-subtag list;
// empty clears the preference. Validation is the handler's responsibility.
func (r *UserRepository) UpdatePreferredSubtitleLangs(ctx context.Context, id string, langs string) error {
	_, err := r.db.ExecContext(
		ctx,
		`
        UPDATE users
        SET preferred_subtitle_langs = ?,
            updated_at = ?
        WHERE id = ?
        `,
		langs,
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
	var disabled int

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
		&disabled,
		&u.PreferredAudioLangs,
		&u.PreferredSubtitleLangs,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}
	u.OIDCIssuer = oidcIssuer.String
	u.OIDCSubject = oidcSubject.String
	u.Disabled = disabled != 0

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
            oidc_subject,
            disabled,
            preferred_audio_langs,
            preferred_subtitle_langs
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

// GetGuest returns the singleton guest user, or nil when absent.
func (r *UserRepository) GetGuest(ctx context.Context) (*model.User, error) {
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
            oidc_subject,
            disabled,
            preferred_audio_langs,
            preferred_subtitle_langs
        FROM users
        WHERE role = 'guest'
        LIMIT 1
        `)
	return scanUser(row)
}

// EnsureGuest creates the singleton guest account when missing. The
// guest starts disabled with an unusable random password hash: it
// can never sign in with a password, and anonymous access stays
// closed until an admin enables it. Idempotent.
func (r *UserRepository) EnsureGuest(ctx context.Context) error {
	existing, err := r.GetGuest(ctx)
	if err != nil {
		return err
	}
	if existing != nil {
		return nil
	}
	randomPw := make([]byte, 32)
	if _, err := rand.Read(randomPw); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(randomPw)), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return r.Create(ctx, &model.User{
		Username: "guest",
		Password: string(hash),
		Role:     model.RoleGuest,
		Disabled: true,
	})
}

// SetDisabled flips a user's disabled flag.
func (r *UserRepository) SetDisabled(ctx context.Context, id string, disabled bool) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET disabled = ?, updated_at = ? WHERE id = ?`, boolToInt(disabled), nowString(), id)
	return err
}

// Admin user management sentinels. Handlers map these to user-facing
// errors; the database guards stay here so concurrent admins cannot
// remove the last active administrator.
var (
	ErrLastActiveAdmin = errors.New("last active admin")
	ErrSystemUser      = errors.New("system-managed user")
	ErrUserNotFound    = errors.New("user not found")
)

// ListForAdmin returns all users, including the singleton guest, ordered
// with real accounts first and then by username. Password hashes are
// deliberately excluded: admin management never needs them.
func (r *UserRepository) ListForAdmin(ctx context.Context) ([]*model.User, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, username, role, preferred_language, created_at, updated_at,
		       oidc_issuer, oidc_subject, disabled, preferred_audio_langs,
		       preferred_subtitle_langs
		FROM users
		ORDER BY CASE WHEN role = 'guest' THEN 1 ELSE 0 END, username
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	users := []*model.User{}
	for rows.Next() {
		var u model.User
		var oidcIssuer, oidcSubject sql.NullString
		var disabled int
		if err := rows.Scan(
			&u.ID, &u.Username, &u.Role, &u.PreferredLanguage,
			&u.CreatedAt, &u.UpdatedAt, &oidcIssuer, &oidcSubject,
			&disabled, &u.PreferredAudioLangs, &u.PreferredSubtitleLangs,
		); err != nil {
			return nil, err
		}
		u.OIDCIssuer = oidcIssuer.String
		u.OIDCSubject = oidcSubject.String
		u.Disabled = disabled != 0
		users = append(users, &u)
	}
	return users, rows.Err()
}

// CountActiveAdmins returns the number of enabled admin accounts.
func (r *UserRepository) CountActiveAdmins(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE role = 'admin' AND disabled = 0`,
	).Scan(&count)
	return count, err
}

// UpdateAccess changes a user's role and disabled state. The guarded
// UPDATE makes the last-active-admin rule atomic even when two admins
// submit changes concurrently.
func (r *UserRepository) UpdateAccess(ctx context.Context, id, role string, disabled bool) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET role = ?, disabled = ?, updated_at = ?
		WHERE id = ? AND role <> 'guest'
		  AND (
			role <> 'admin' OR disabled = 1
			OR (? = 'admin' AND ? = 0)
			OR (SELECT COUNT(*) FROM users WHERE role = 'admin' AND disabled = 0) > 1
		  )
	`, role, boolToInt(disabled), nowString(), id, role, boolToInt(disabled))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}

	u, err := r.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if u == nil {
		return ErrUserNotFound
	}
	if u.Role == model.RoleGuest {
		return ErrSystemUser
	}
	return ErrLastActiveAdmin
}

// DeleteManagedUser removes a user and all user-owned rows in one
// transaction. The final DELETE is guarded so a concurrent admin change
// cannot leave the system without an active administrator.
func (r *UserRepository) DeleteManagedUser(ctx context.Context, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var role string
	err = tx.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ?`, id).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}
	if role == model.RoleGuest {
		return ErrSystemUser
	}

	for _, table := range []string{"watch_progress", "user_media_status", "library_permissions"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id = ?`, id); err != nil {
			return err
		}
	}

	res, err := tx.ExecContext(ctx, `
		DELETE FROM users
		WHERE id = ? AND role <> 'guest'
		  AND (
			role <> 'admin' OR disabled = 1
			OR (SELECT COUNT(*) FROM users WHERE role = 'admin' AND disabled = 0) > 1
		  )
	`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrLastActiveAdmin
	}
	return tx.Commit()
}
