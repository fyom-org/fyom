package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Import change detection: every reconciled item stores a signature
// over the stat state (mtime+size, plus ETag on S3) of its NFO, its
// video file(s), and its artwork. When a re-scan computes the same
// signature as the stored one, the item is unchanged and the row is
// not rewritten — this keeps scheduled re-scans near-free on large
// libraries instead of re-updating every row.

func (imp *Importer) statToken(ctx context.Context, path string) string {
	st, ok := imp.fs.Stat(ctx, path)
	if !ok {
		return "absent"
	}
	return fmt.Sprintf("%d:%d:%s", st.ModTime.UnixNano(), st.Size, st.ETag)
}

// computeImportSignature hashes the current stat state of the item's
// source files. videoPaths are sorted internally; imagePaths keep
// their given order with empties/duplicates dropped. The paths
// themselves are part of each component, so a renamed file changes
// the signature even when its stat does not.
func (imp *Importer) computeImportSignature(ctx context.Context, nfoPath string, videoPaths, imagePaths []string) string {
	var b strings.Builder
	b.WriteString("import-signature-v2\n")
	if nfoPath != "" {
		fmt.Fprintf(&b, "nfo=%s|%s\n", nfoPath, imp.statToken(ctx, nfoPath))
	}
	videos := append([]string(nil), videoPaths...)
	sort.Strings(videos)
	for _, p := range videos {
		if p != "" {
			fmt.Fprintf(&b, "v=%s|%s\n", p, imp.statToken(ctx, p))
		}
	}
	seen := make(map[string]bool)
	for _, p := range imagePaths {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		fmt.Fprintf(&b, "i=%s|%s\n", p, imp.statToken(ctx, p))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// signatureUnchanged reports whether a stored signature matches the
// freshly computed one. Empty signatures (rows predating migration
// 0027) never match, so they are rewritten once and then tracked.
func signatureUnchanged(stored, current string) bool {
	return current != "" && stored == current
}
