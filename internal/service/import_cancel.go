package service

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// activeImports tracks the cancel func of every in-flight async import,
// keyed by library ID. It exists so that deleting a library can stop the
// import that is still writing items for it; without it runImport would run
// on a detached context until it finished and resurrect media items for a
// library that no longer exists (media_items.library_id has no FK).
var activeImports = struct {
	sync.Mutex
	byLibrary map[string]*runningImport
}{byLibrary: make(map[string]*runningImport)}

type runningImport struct {
	id     int64
	cancel context.CancelFunc
	done   chan struct{}
}

var importRunSeq atomic.Int64

// registerRunningImport derives a cancellable context for an async import
// and records it under libraryID (when non-empty). The returned cleanup
// func must be called when the import ends; it unregisters the run,
// cancels its context, and closes the run's done channel.
func registerRunningImport(libraryID string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	if libraryID == "" {
		return ctx, cancel
	}
	run := &runningImport{
		id:     importRunSeq.Add(1),
		cancel: cancel,
		done:   make(chan struct{}),
	}
	activeImports.Lock()
	activeImports.byLibrary[libraryID] = run
	activeImports.Unlock()

	return ctx, func() {
		activeImports.Lock()
		if current := activeImports.byLibrary[libraryID]; current != nil && current.id == run.id {
			delete(activeImports.byLibrary, libraryID)
		}
		activeImports.Unlock()
		cancel()
		close(run.done)
	}
}

// CancelLibraryImport stops the in-flight async import for libraryID, if
// any, without waiting for it to notice. Reports whether one was cancelled.
func CancelLibraryImport(libraryID string) bool {
	activeImports.Lock()
	run := activeImports.byLibrary[libraryID]
	activeImports.Unlock()

	if run == nil {
		return false
	}
	run.cancel()
	return true
}

// CancelLibraryImportAndWait is CancelLibraryImport plus a bounded wait
// for the import goroutine to actually stop, so a caller deleting the
// library cannot race a last in-flight candidate write. Returns false when
// no import was running or when the wait timed out.
func CancelLibraryImportAndWait(libraryID string, timeout time.Duration) bool {
	activeImports.Lock()
	run := activeImports.byLibrary[libraryID]
	activeImports.Unlock()

	if run == nil {
		return false
	}
	run.cancel()
	if timeout <= 0 {
		return false
	}
	select {
	case <-run.done:
		return true
	case <-time.After(timeout):
		return false
	}
}
