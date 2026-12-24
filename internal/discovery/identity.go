package discovery

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// IdentityStore persists the discovery identity.
type IdentityStore interface {
	LoadNodeID(ctx context.Context) (string, error)
	SaveNodeID(ctx context.Context, id string) error
}

// EnsureNodeID returns the persistent discovery identity, creating it
// on first use. The id is a random UUID used for display deduplication
// only; it is not an authentication credential.
func EnsureNodeID(ctx context.Context, store IdentityStore) (string, error) {
	id, err := store.LoadNodeID(ctx)
	if err == nil && id != "" {
		return id, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("read discovery node id: %w", err)
	}

	id = uuid.NewString()
	if err := store.SaveNodeID(ctx, id); err != nil {
		return "", fmt.Errorf("persist discovery node id: %w", err)
	}
	return id, nil
}
