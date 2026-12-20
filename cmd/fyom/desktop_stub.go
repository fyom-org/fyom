//go:build (!desktop && !android && !ios) || server

package main

import (
	"context"
	"fmt"

	"github.com/fyom-org/fyom/internal/app"
)

// desktopRuntime holds the runtime reference for the MyGo shutdown path.
// It is nil in non-desktop builds. Assigned by main.go, read by desktop.go.
//
//nolint:unused
var desktopRuntime *app.DesktopRuntime

// runDesktopWithRuntime is the non-desktop stub: server builds
// (including the Docker image) exclude the MyGo shell entirely so
// they stay statically linked and free of WebView dependencies.
func runDesktopWithRuntime(_ context.Context, _ *app.DesktopRuntime) error {
	return fmt.Errorf("desktop mode is not available in this build (rebuild with -tags desktop)")
}

// lanClientRequested is false without the MyGo shell: a server build
// never runs as a LAN client.
func lanClientRequested() bool { return false }

// runLANDesktop is unreachable in this build.
func runLANDesktop() error {
	return fmt.Errorf("desktop mode is not available in this build (rebuild with -tags desktop)")
}
