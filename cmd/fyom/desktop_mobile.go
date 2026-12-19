//go:build android || ios

package main

import (
	"path/filepath"

	"github.com/egoist/mygo"
)

func init() {
	// A phone has no serve mode: launching the app always opens the UI.
	defaultMode = "desktop"
}

// defaultDesktopDBPath keeps the catalog in the app's writable user data
// directory: the executable's directory is read-only on both platforms.
func defaultDesktopDBPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "fyom.db"), nil
}
