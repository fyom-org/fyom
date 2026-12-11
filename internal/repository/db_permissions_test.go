package repository

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnsureDatabaseParentDirRejectsUnwritableDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix permission bits required")
	}
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o555))
	// Restore writability so TempDir cleanup can remove the tree.
	defer func() { _ = os.Chmod(dir, 0o755) }()

	err := ensureDatabaseParentDir(filepath.Join(dir, "fyom.db"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "not writable")
}

func TestEnsureDatabaseParentDirAcceptsWritableDir(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, ensureDatabaseParentDir(filepath.Join(dir, "sub", "fyom.db")))
}
