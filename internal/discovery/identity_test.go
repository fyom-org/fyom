package discovery

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

type memoryIdentityStore struct {
	id string
}

func (s *memoryIdentityStore) LoadNodeID(context.Context) (string, error) {
	if s.id == "" {
		return "", sql.ErrNoRows
	}
	return s.id, nil
}

func (s *memoryIdentityStore) SaveNodeID(_ context.Context, id string) error {
	s.id = id
	return nil
}

func TestEnsureNodeIDCreatesAndReusesIdentity(t *testing.T) {
	store := &memoryIdentityStore{}
	first, err := EnsureNodeID(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	if first == "" {
		t.Fatal("expected a generated id")
	}
	second, err := EnsureNodeID(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("identity changed: %q != %q", first, second)
	}
}

func TestEnsureNodeIDPropagatesReadError(t *testing.T) {
	want := errors.New("read failed")
	store := &failingIdentityStore{loadErr: want}
	if _, err := EnsureNodeID(context.Background(), store); !errors.Is(err, want) {
		t.Fatalf("err = %v", err)
	}
}

type failingIdentityStore struct {
	loadErr error
	saveErr error
}

func (s *failingIdentityStore) LoadNodeID(context.Context) (string, error) {
	return "", s.loadErr
}

func (s *failingIdentityStore) SaveNodeID(context.Context, string) error {
	return s.saveErr
}
