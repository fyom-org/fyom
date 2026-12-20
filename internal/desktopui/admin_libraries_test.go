package desktopui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A folder the picker copied into the app's cache is moved into app data,
// so clearing the cache does not orphan a library built from it.
func TestKeepPickedPathMovesPickerCopy(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache", "fyom")
	data := filepath.Join(root, "files", "fyom")
	temp := filepath.Join(root, "tmp")
	mygo.App.SetPath(mygo.PathCache, cache)
	mygo.App.SetPath(mygo.PathUserData, data)
	mygo.App.SetPath(mygo.PathTemp, temp)
	t.Cleanup(func() {
		mygo.App.SetPath(mygo.PathCache, "")
		mygo.App.SetPath(mygo.PathUserData, "")
		mygo.App.SetPath(mygo.PathTemp, "")
	})

	picked := filepath.Join(root, "cache", "picked", "42", "Movies")
	if err := os.MkdirAll(picked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(picked, "a.mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := keepPickedPath(picked)
	if !pathWithin(data, got) {
		t.Fatalf("kept path %q is not in app data %q", got, data)
	}
	if data, err := os.ReadFile(filepath.Join(got, "a.mkv")); err != nil || string(data) != "x" {
		t.Fatalf("moved copy unreadable: %v", err)
	}
	if _, err := os.Stat(picked); !os.IsNotExist(err) {
		t.Errorf("picker copy %q still exists", picked)
	}

	persistent := filepath.Join(data, "media")
	if err := os.MkdirAll(persistent, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := keepPickedPath(persistent); got != persistent {
		t.Errorf("persistent path moved to %q", got)
	}

	outside := filepath.Join(root, "elsewhere")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := keepPickedPath(outside); got != outside {
		t.Errorf("unrelated path moved to %q", got)
	}
}

// The library form names the missing field instead of a generic error, so
// a phone user who never got a path from the picker knows what to fix.
func TestAdminLibraryFormExplainsMissingFields(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "admin", "secret1")
	app.router.Push("/admin/libraries")
	waitForText(t, tt, "New library")
	settle(tt, 30)

	if err := tt.Click("Submit library"); err != nil {
		t.Fatalf("submit empty: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Library name is required.")

	if err := tt.Focus("Library name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Docs")
	if err := tt.Click("Submit library"); err != nil {
		t.Fatalf("submit without source: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Choose a source folder.")

	if err := tt.Focus("Source path"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/tmp/media")
	if err := tt.Click("Submit library"); err != nil {
		t.Fatalf("submit complete form: %v (texts=%q)", err, tt.Texts())
	}
	fake := app.api.(*fakeAPI)
	waitFor(t, tt, "created library", func() bool { return fake.createdLib != nil })
	if got := fake.createdLib; got.Name != "Docs" || got.SourcePath != "/tmp/media" || got.ProviderID != "local" {
		t.Fatalf("created library = %+v", got)
	}
}
