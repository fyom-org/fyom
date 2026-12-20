package desktopui

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/fyom-org/fyom/internal/client"
)

// remoteResolver resolves playback inside a LAN client. The server
// exposes relative presigned stream URLs and bearer-authorized
// subtitle URLs; libmpv needs absolute addresses, and subtitles need
// the session token forwarded as a header.
type remoteResolver struct {
	api *client.Client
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

// ResolveSubtitleFiles lists the item's external subtitles as absolute
// URLs. The list endpoint requires the session token; the player sends
// it when the stream is served by the same host (see AuthHeaders).
func (r *remoteResolver) ResolveSubtitleFiles(ctx context.Context, itemID string) ([]client.SubtitleFile, error) {
	subs, err := r.api.ListSubtitles(ctx, itemID)
	if err != nil {
		return nil, err
	}
	out := make([]client.SubtitleFile, 0, len(subs))
	for _, sub := range subs {
		out = append(out, client.SubtitleFile{
			Path:     r.api.SubtitleURL(itemID, sub.Index),
			Language: sub.Language,
			Default:  sub.Default,
		})
	}
	return out, nil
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
