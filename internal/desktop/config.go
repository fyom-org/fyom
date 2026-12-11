package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fyom/fyom/internal/playback"
)

// Config is the desktop-local configuration (fyom-desktop.json). It is
// intentionally separate from the backend fyom.yaml: it describes the
// current machine's external player, not server behavior.
type Config struct {
	Player playback.Config `json:"player"`
}

// DefaultConfig returns the empty desktop configuration.
func DefaultConfig() *Config {
	return &Config{}
}

// PlatformConfigPath returns the per-user desktop config path:
// Windows %APPDATA%\fyom\fyom-desktop.json, macOS
// ~/Library/Application Support/fyom/fyom-desktop.json, Linux
// ${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json (via
// os.UserConfigDir on every platform).
func PlatformConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "fyom", "fyom-desktop.json"), nil
}

// LoadConfig reads the desktop config from path (the platform path
// when empty). A missing file yields defaults without error; malformed
// JSON yields defaults plus the parse error so callers can warn and
// continue. AllowedRoots are normalized to absolute paths on load.
func LoadConfig(path string) (*Config, error) {
	cfg := DefaultConfig()
	if path == "" {
		resolved, pathErr := PlatformConfigPath()
		if pathErr == nil {
			path = resolved
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return DefaultConfig(), fmt.Errorf("parse desktop config: %w", err)
	}
	cfg.Player.AllowedRoots = absolutizeRoots(cfg.Player.AllowedRoots)
	return cfg, nil
}

func absolutizeRoots(roots []string) []string {
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		if root == "" {
			continue
		}
		if abs, err := filepath.Abs(root); err == nil {
			out = append(out, abs)
		} else {
			out = append(out, filepath.Clean(root))
		}
	}
	return out
}

// ApplyDesktopEnvOverrides applies FYOM_EXTERNAL_PLAYER,
// FYOM_EXTERNAL_PLAYER_ARGS (comma-separated), and FYOM_ALLOWED_ROOTS
// (OS path-list separated) on top of file configuration. Empty env
// values never overwrite.
func ApplyDesktopEnvOverrides(cfg *Config) {
	if v := os.Getenv("FYOM_EXTERNAL_PLAYER"); v != "" {
		cfg.Player.Command = v
	}
	if v := os.Getenv("FYOM_EXTERNAL_PLAYER_ARGS"); v != "" {
		parts := strings.Split(v, ",")
		args := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				args = append(args, p)
			}
		}
		cfg.Player.Args = args
	}
	if v := os.Getenv("FYOM_ALLOWED_ROOTS"); v != "" {
		cfg.Player.AllowedRoots = absolutizeRoots(strings.Split(v, string(filepath.ListSeparator)))
	}
}
