package pathguard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func writeGuardFile(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
}

func TestValidate_InsideRoot(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "sub", "movie.mkv")
	writeGuardFile(t, file)

	realPath, ok := Validate(file, []string{root})
	require.True(t, ok)
	require.Equal(t, file, realPath)
}

func TestValidate_OutsideAndSiblingPrefixDenied(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lib")
	sibling := filepath.Join(filepath.Dir(root), "lib2")
	file := filepath.Join(sibling, "movie.mkv")
	writeGuardFile(t, file)
	require.NoError(t, os.MkdirAll(root, 0o755))

	_, ok := Validate(file, []string{root})
	require.False(t, ok)
}

func TestValidate_TraversalDenied(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "inner")
	require.NoError(t, os.MkdirAll(root, 0o755))
	secret := filepath.Join(base, "secret.mkv")
	writeGuardFile(t, secret)

	_, ok := Validate(filepath.Join(root, "..", "secret.mkv"), []string{root})
	require.False(t, ok)
}

func TestValidate_SymlinkEscapeDenied(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "evil.mkv")
	writeGuardFile(t, outside)
	link := filepath.Join(root, "link.mkv")
	require.NoError(t, os.Symlink(outside, link))

	_, ok := Validate(link, []string{root})
	require.False(t, ok)
}

func TestValidate_SymlinkedRootBothDirections(t *testing.T) {
	realRoot := t.TempDir()
	file := filepath.Join(realRoot, "movie.mkv")
	writeGuardFile(t, file)
	linkRoot := filepath.Join(t.TempDir(), "linkroot")
	require.NoError(t, os.Symlink(realRoot, linkRoot))

	// File addressed by its real path, root configured as the symlink.
	_, ok := Validate(file, []string{linkRoot})
	require.True(t, ok)

	// File addressed through the symlink, root configured as symlink.
	_, ok = Validate(filepath.Join(linkRoot, "movie.mkv"), []string{linkRoot})
	require.True(t, ok)
}

func TestValidate_EmptyRootsDenyAll(t *testing.T) {
	file := filepath.Join(t.TempDir(), "movie.mkv")
	writeGuardFile(t, file)

	_, ok := Validate(file, nil)
	require.False(t, ok)
}

func TestLibraryRootsOrder(t *testing.T) {
	require.Equal(t, []string{"/lib", "/root"}, LibraryRoots("/lib", "/root"))
	require.Equal(t, []string{"/root"}, LibraryRoots("", "/root"))
	require.Empty(t, LibraryRoots("", ""))
}
