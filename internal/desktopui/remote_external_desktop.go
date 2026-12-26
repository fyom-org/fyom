//go:build !android && !ios

package desktopui

import (
	"net/http"

	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/playback"
)

func launchRemoteExternal(source string, position int) error {
	target := playback.LaunchTarget{Kind: playback.TargetURL, Value: source}
	_, err := playback.NewService(playback.Config{}, nil, nil, nil).LaunchResolved(target, "", position)
	if playback.IsPlayerNotFound(err) {
		return &client.APIError{Status: http.StatusServiceUnavailable, Code: "playback_player_not_found"}
	}
	if playback.IsLaunchFailed(err) {
		return &client.APIError{Status: http.StatusInternalServerError, Code: "playback_launch_failed"}
	}
	return err
}
