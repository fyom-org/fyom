package desktopui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const (
	libraryDensityComfortable = "comfortable"
	libraryDensityCompact     = "compact"
	libraryViewGrid           = "grid"
	libraryViewList           = "list"
)

// LibraryPreferences are the native UI preferences that persist between
// launches. They live in their own small file because desktop-specific
// player settings and server credentials have separate stores.
type LibraryPreferences struct {
	LibraryDensity   string `json:"library_density,omitempty"`
	LibraryView      string `json:"library_view,omitempty"`
	SeasonsCollapsed bool   `json:"seasons_collapsed,omitempty"`
	CastHidden       bool   `json:"cast_hidden,omitempty"`
	SidebarCollapsed bool   `json:"sidebar_collapsed,omitempty"`
}

// PreferencesStore persists native UI preferences.
type PreferencesStore interface {
	Load() LibraryPreferences
	Save(LibraryPreferences) error
}

// FilePreferencesStore stores preferences as JSON in a directory.
type FilePreferencesStore struct {
	path string
	mu   sync.Mutex
}

// NewFilePreferencesStore stores preferences.json under dir (created on
// save).
func NewFilePreferencesStore(dir string) *FilePreferencesStore {
	return &FilePreferencesStore{path: filepath.Join(dir, "preferences.json")}
}

// Load returns the saved preferences, or defaults when the file is absent
// or unreadable.
func (s *FilePreferencesStore) Load() LibraryPreferences {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if err != nil {
		return LibraryPreferences{}
	}
	var prefs LibraryPreferences
	if err := json.Unmarshal(data, &prefs); err != nil {
		return LibraryPreferences{}
	}
	switch prefs.LibraryDensity {
	case libraryDensityComfortable, libraryDensityCompact:
	default:
		prefs.LibraryDensity = ""
	}
	switch prefs.LibraryView {
	case libraryViewGrid, libraryViewList:
	default:
		prefs.LibraryView = ""
	}
	return prefs
}

// Save writes the preferences atomically.
func (s *FilePreferencesStore) Save(prefs LibraryPreferences) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// NewUserPreferencesStore returns the production preference store under
// the user's fyom configuration directory. A config-dir failure falls back
// to memory rather than writing beside the executable.
func NewUserPreferencesStore() PreferencesStore {
	dir, err := os.UserConfigDir()
	if err != nil {
		return &MemoryPreferencesStore{}
	}
	return NewFilePreferencesStore(filepath.Join(dir, "fyom"))
}

// MemoryPreferencesStore is an in-memory PreferencesStore for tests.
type MemoryPreferencesStore struct {
	mu    sync.Mutex
	Prefs LibraryPreferences
}

// Load returns the current in-memory preferences.
func (s *MemoryPreferencesStore) Load() LibraryPreferences {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Prefs
}

// Save records the preferences in memory.
func (s *MemoryPreferencesStore) Save(prefs LibraryPreferences) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Prefs = prefs
	return nil
}

// normalizeLibraryDensity maps missing or unknown values to comfortable.
func normalizeLibraryDensity(density string) string {
	if density == libraryDensityCompact {
		return libraryDensityCompact
	}
	return libraryDensityComfortable
}

// normalizeLibraryView maps missing or unknown values to grid.
func normalizeLibraryView(view string) string {
	if view == libraryViewList {
		return libraryViewList
	}
	return libraryViewGrid
}
