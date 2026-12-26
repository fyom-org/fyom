//go:build android || ios

package desktopui

import (
	"net/http"

	"github.com/fyom-org/fyom/internal/client"
)

// Phones hand streams to other apps through the mobile share actions;
// desktop process launching and its server playback service are excluded.
func launchRemoteExternal(string, int) error {
	return &client.APIError{Status: http.StatusServiceUnavailable, Code: "playback_player_not_found"}
}
