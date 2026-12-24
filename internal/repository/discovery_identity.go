package repository

import "context"

// NodeIdentityRepository persists the singleton discovery identity.
type NodeIdentityRepository struct {
	db *DB
}

// NewNodeIdentityRepository returns a repository for the local node's
// LAN discovery identity.
func NewNodeIdentityRepository(db *DB) *NodeIdentityRepository {
	return &NodeIdentityRepository{db: db}
}

// LoadNodeID returns the stored node id, or sql.ErrNoRows when the
// node has not advertised itself before.
func (r *NodeIdentityRepository) LoadNodeID(ctx context.Context) (string, error) {
	var id string
	err := r.db.QueryRowContext(ctx, `SELECT node_id FROM discovery_identity WHERE singleton = 1`).Scan(&id)
	return id, err
}

// SaveNodeID stores the singleton node id.
func (r *NodeIdentityRepository) SaveNodeID(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO discovery_identity (singleton, node_id) VALUES (1, ?)
		ON CONFLICT(singleton) DO UPDATE SET node_id = excluded.node_id`, id)
	return err
}
