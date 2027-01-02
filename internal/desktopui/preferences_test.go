package desktopui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFilePreferencesStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewFilePreferencesStore(dir)

	if got := store.Load(); got.LibraryDensity != "" {
		t.Fatalf("empty store = %+v, want zero value", got)
	}

	want := LibraryPreferences{LibraryDensity: libraryDensityCompact, LibraryView: libraryViewList, SeasonsCollapsed: true, CastHidden: true, SidebarCollapsed: true}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "preferences.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("preferences mode = %o, want 600", perm)
	}

	reopened := NewFilePreferencesStore(dir)
	if got := reopened.Load(); got != want {
		t.Fatalf("reloaded preferences = %+v, want %+v", got, want)
	}
}

func TestFilePreferencesStoreRejectsInvalidDensity(t *testing.T) {
	store := NewFilePreferencesStore(t.TempDir())
	if err := store.Save(LibraryPreferences{LibraryDensity: "huge"}); err != nil {
		t.Fatal(err)
	}
	if got := store.Load().LibraryDensity; got != "" {
		t.Fatalf("invalid density = %q, want empty", got)
	}
}

func TestFilePreferencesStoreRejectsInvalidView(t *testing.T) {
	store := NewFilePreferencesStore(t.TempDir())
	if err := store.Save(LibraryPreferences{LibraryView: "table"}); err != nil {
		t.Fatal(err)
	}
	if got := store.Load().LibraryView; got != "" {
		t.Fatalf("invalid view = %q, want empty", got)
	}
}
