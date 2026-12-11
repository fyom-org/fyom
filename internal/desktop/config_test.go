package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadConfig_MissingFileDefaults(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "absent.json"))
	require.NoError(t, err)
	require.Equal(t, "", cfg.Player.Command)
	require.Empty(t, cfg.Player.Args)
}

func TestLoadConfig_ParsesAndAbsolutizes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fyom-desktop.json")
	content := `{"player":{"command":"mpv","args":["--hwdec=auto"],"allowedRoots":["relative/media"]}}`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))

	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	require.Equal(t, "mpv", cfg.Player.Command)
	require.Equal(t, []string{"--hwdec=auto"}, cfg.Player.Args)
	require.Len(t, cfg.Player.AllowedRoots, 1)
	require.True(t, filepath.IsAbs(cfg.Player.AllowedRoots[0]))
}

func TestLoadConfig_MalformedReturnsDefaultsAndError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fyom-desktop.json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o644))

	cfg, err := LoadConfig(path)
	require.Error(t, err)
	require.Equal(t, "", cfg.Player.Command)
}

func TestApplyDesktopEnvOverrides(t *testing.T) {
	t.Setenv("FYOM_EXTERNAL_PLAYER", "vlc")
	t.Setenv("FYOM_EXTERNAL_PLAYER_ARGS", "--fullscreen, --qt-minimal-view")
	roots := filepath.Join(t.TempDir(), "media")
	t.Setenv("FYOM_ALLOWED_ROOTS", roots)

	cfg := DefaultConfig()
	ApplyDesktopEnvOverrides(cfg)

	require.Equal(t, "vlc", cfg.Player.Command)
	require.Equal(t, []string{"--fullscreen", "--qt-minimal-view"}, cfg.Player.Args)
	require.Equal(t, []string{roots}, cfg.Player.AllowedRoots)
}

func TestApplyDesktopEnvOverrides_EmptyEnvKeepsFileValues(t *testing.T) {
	t.Setenv("FYOM_EXTERNAL_PLAYER", "")
	cfg := &Config{}
	cfg.Player.Command = "mpv"
	ApplyDesktopEnvOverrides(cfg)
	require.Equal(t, "mpv", cfg.Player.Command)
}
