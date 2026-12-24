package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestNodeIdentityRepositoryRoundTrip(t *testing.T) {
	db := setupMigrationTestDB(t)
	repo := NewNodeIdentityRepository(db)
	ctx := context.Background()

	if _, err := repo.LoadNodeID(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("empty LoadNodeID error = %v", err)
	}
	if err := repo.SaveNodeID(ctx, "node-1"); err != nil {
		t.Fatal(err)
	}
	id, err := repo.LoadNodeID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if id != "node-1" {
		t.Fatalf("id = %q", id)
	}

	if err := repo.SaveNodeID(ctx, "node-2"); err != nil {
		t.Fatal(err)
	}
	id, err = repo.LoadNodeID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if id != "node-2" {
		t.Fatalf("id after update = %q", id)
	}
}
