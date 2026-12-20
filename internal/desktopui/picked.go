package desktopui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// mobilePlatform reports whether the app runs on a phone, where the system
// picker returns copies instead of paths into other apps' folders.
func mobilePlatform() bool { return runtime.GOOS == "android" || runtime.GOOS == "ios" }

// keepPickedPath returns a persistent path for a folder the system picker
// copied into the app.
//
// Phones give apps no paths into other apps' documents, so the picker
// hands back copies; mygo puts them in the app's cache or temp directory,
// which the system may empty at any time. A library rooted there would
// lose its files. The copy is renamed into the app's data directory
// instead (same filesystem, so the move is immediate), and the original
// path is returned when it already is persistent or the move fails.
func keepPickedPath(path string) string {
	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return path
	}
	if pathWithin(dataDir, path) {
		return path
	}
	cacheDir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return path
	}
	tempDir, err := mygo.App.Path(mygo.PathTemp)
	if err != nil {
		return path
	}
	// PathCache is the app's own cache directory; the picker writes to
	// its parent, as <cache>/picked/<id>/<name>.
	purgable := []string{filepath.Dir(cacheDir), tempDir}
	for _, root := range purgable {
		if !pathWithin(root, path) {
			continue
		}
		dest := filepath.Join(dataDir, "picked", fmt.Sprintf("%d", time.Now().UnixNano()), filepath.Base(path))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return path
		}
		if err := os.Rename(path, dest); err != nil {
			return path
		}
		return dest
	}
	return path
}

// pathWithin reports whether path is inside root (and not root itself).
func pathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
