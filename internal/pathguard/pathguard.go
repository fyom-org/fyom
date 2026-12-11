// Package pathguard validates local filesystem paths against allowed
// roots. It is shared by HTTP file serving (handler) and external
// player launching (playback): a path must stay under an allowed root
// both textually (after Clean) and after symlink resolution.
package pathguard

import (
	"path/filepath"
	"strings"
)

// LibraryRoots returns the allowed roots derived from a library's
// configured source path and an item's import root, in that order.
// Empty inputs contribute nothing; callers decide the empty-set policy
// (HTTP serving falls back further, external launching denies).
func LibraryRoots(librarySourcePath, itemRootPath string) []string {
	roots := make([]string, 0, 2)
	if librarySourcePath != "" {
		roots = append(roots, librarySourcePath)
	}
	if itemRootPath != "" {
		roots = append(roots, itemRootPath)
	}
	return roots
}

// UnderAnyRoot reports whether path (already cleaned) equals a root or
// lives beneath one.
func UnderAnyRoot(path string, roots []string) bool {
	for _, root := range roots {
		cleanedRoot := filepath.Clean(root)
		if path == cleanedRoot {
			return true
		}
		if strings.HasPrefix(path, cleanedRoot+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// Validate verifies path stays under an allowed root textually (after
// Clean, against either the textual roots or their symlink-resolved
// forms so symlinked roots work in both directions) and after symlink
// resolution of the path itself. It returns the resolved real path to
// open. An empty root set denies everything.
func Validate(path string, roots []string) (string, bool) {
	clean := filepath.Clean(path)
	realRoots := make([]string, 0, len(roots))
	for _, root := range roots {
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			realRoots = append(realRoots, resolved)
		} else {
			realRoots = append(realRoots, filepath.Clean(root))
		}
	}
	if !UnderAnyRoot(clean, roots) {
		if !UnderAnyRoot(clean, realRoots) {
			return "", false
		}
	}
	realPath, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", false
	}
	if !UnderAnyRoot(realPath, realRoots) {
		return "", false
	}
	return realPath, true
}
