package desktopui

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/playback"
)

// remoteResolver resolves playback inside a LAN client. The server
// exposes relative presigned stream URLs and bearer-authorized
// subtitles; libmpv needs an absolute stream address, while subtitles
// are downloaded locally through the authenticated API.
type remoteResolver struct {
	api            *client.Client
	launchResolved func(target playback.LaunchTarget, position int) error
}

// ResolvePlaybackSource returns the absolute stream URL of an item.
func (r *remoteResolver) ResolvePlaybackSource(ctx context.Context, itemID string) (string, error) {
	item, err := r.api.MediaDetail(ctx, itemID)
	if err != nil {
		return "", err
	}
	stream := item.Stream()
	if stream == "" {
		return "", fmt.Errorf("no playable source for this item")
	}
	return r.api.AbsoluteURL(stream), nil
}

// LaunchExternal starts a player on the desktop client for a remote
// item. The server only resolves the presigned URL and saved position;
// its host-only external-play endpoint is deliberately not called.
func (r *remoteResolver) LaunchExternal(ctx context.Context, itemID string) error {
	source, err := r.ResolvePlaybackSource(ctx, itemID)
	if err != nil {
		return err
	}
	position := 0
	if progress, err := r.api.GetProgress(ctx, itemID); err == nil && progress != nil && !progress.Finished {
		position = progress.Position
	}
	target := playback.LaunchTarget{Kind: playback.TargetURL, Value: source}
	if r.launchResolved != nil {
		return r.launchResolved(target, position)
	}
	_, err = playback.NewService(playback.Config{}, nil, nil, nil).LaunchResolved(target, "", position)
	if playback.IsPlayerNotFound(err) {
		return &client.APIError{Status: http.StatusServiceUnavailable, Code: "playback_player_not_found"}
	}
	if playback.IsLaunchFailed(err) {
		return &client.APIError{Status: http.StatusInternalServerError, Code: "playback_launch_failed"}
	}
	return err
}

// ResolveSubtitleFiles downloads the item's external subtitles through
// the authenticated API and keeps subtitle access on the client transport.
func (r *remoteResolver) ResolveSubtitleFiles(ctx context.Context, itemID string) ([]client.SubtitleFile, error) {
	subs, err := r.api.ListSubtitles(ctx, itemID)
	if err != nil {
		return nil, err
	}
	out := make([]client.SubtitleFile, 0, len(subs))
	for _, sub := range subs {
		f, err := os.CreateTemp("", "fyom-subtitle-*"+filepath.Ext(sub.FileName))
		if err != nil {
			cleanupSubtitleFiles(out)
			return nil, err
		}
		path := f.Name()
		if err := r.api.DownloadSubtitle(ctx, itemID, sub.Index, f); err != nil {
			_ = f.Close()
			_ = os.Remove(path)
			cleanupSubtitleFiles(out)
			return nil, err
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(path)
			cleanupSubtitleFiles(out)
			return nil, err
		}
		out = append(out, client.SubtitleFile{
			Path:            path,
			FileName:        sub.FileName,
			Language:        sub.Language,
			Title:           sub.Title,
			Default:         sub.Default,
			Forced:          sub.Forced,
			HearingImpaired: sub.HearingImpaired,
			Temporary:       true,
		})
	}
	return out, nil
}

func cleanupSubtitleFiles(subs []client.SubtitleFile) {
	for _, sub := range subs {
		if sub.Temporary {
			_ = os.Remove(sub.Path)
		}
	}
}

// AuthHeaders returns the headers libmpv must send for a source. Only
// a source served by the configured server gets the token: an S3 or
// peer-server URL is a different origin, and the token must not leak
// there. Those providers have no local subtitle sidecars, so nothing
// else needs the header.
func (r *remoteResolver) AuthHeaders(source string) map[string]string {
	base := r.api.BaseURL()
	if base == "" || source == "" {
		return nil
	}
	if !sameOrigin(base, source) {
		return nil
	}
	token := r.api.Token()
	if token == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + token}
}

func sameOrigin(base, raw string) bool {
	b, err := url.Parse(base)
	if err != nil {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.IsAbs() {
		return strings.EqualFold(b.Scheme, u.Scheme) && strings.EqualFold(b.Host, u.Host)
	}
	return true
}
