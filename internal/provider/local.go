package provider

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/pkg/presign"
)

// LocalProvider serves media from the local filesystem.
// It generates HMAC-presigned URLs pointing to /api/v1/media/{id}/...
// The presign middleware on those routes validates exp+sig before serving.
type LocalProvider struct {
	signer *presign.Signer
}

// NewLocalProvider creates a LocalProvider backed by the given Signer.
func NewLocalProvider(signer *presign.Signer) *LocalProvider {
	return &LocalProvider{signer: signer}
}

// ID returns the provider identifier.
func (p *LocalProvider) ID() string { return "local" }

// Type returns the provider type string.
func (p *LocalProvider) Type() string { return "local" }

// SupportsRedirect returns false: LocalProvider URLs are served by this
// process and must be embedded in JSON responses, not sent as 302 redirects.
func (p *LocalProvider) SupportsRedirect() bool { return false }

// StreamURL generates a presigned URL for streaming the media item.
func (p *LocalProvider) StreamURL(_ context.Context, item *model.MediaItem) (string, error) {
	if item.FilePath == "" {
		return "", nil
	}
	return p.signer.Generate(fmt.Sprintf("/api/v1/media/%s/stream", item.ID)), nil
}

// artworkURL generates a stable URL within each hour-long expiry bucket.
// ImportSignature versions only the artwork covered by the importer signature;
// actor thumbnails omit it because their files are not part of that signature.
func (p *LocalProvider) artworkURL(basePath, version string) string {
	if version != "" {
		basePath += "?v=" + url.QueryEscape(version)
	}
	return p.signer.GenerateWithTimeBucket(basePath, time.Hour)
}

// ActorThumbURL generates a presigned URL for one actor's thumb image.
func (p *LocalProvider) ActorThumbURL(_ context.Context, item *model.MediaItem, thumbPath string) (string, error) {
	if thumbPath == "" {
		return "", nil
	}
	return p.artworkURL(fmt.Sprintf("/api/v1/media/%s/actor-thumb?file=%s", item.ID, url.QueryEscape(thumbPath)), ""), nil
}

// PosterURL generates a presigned URL for the media item's poster image.
func (p *LocalProvider) PosterURL(_ context.Context, item *model.MediaItem) (string, error) {
	if item.PosterPath == "" {
		return "", nil
	}
	return p.artworkURL(fmt.Sprintf("/api/v1/media/%s/poster", item.ID), item.ImportSignature), nil
}

// BackdropURL generates a presigned URL for the media item's backdrop image.
func (p *LocalProvider) BackdropURL(_ context.Context, item *model.MediaItem) (string, error) {
	if item.BackdropPath == "" {
		return "", nil
	}
	return p.artworkURL(fmt.Sprintf("/api/v1/media/%s/backdrop", item.ID), item.ImportSignature), nil
}

// LogoURL generates a presigned URL for the media item's logo image.
func (p *LocalProvider) LogoURL(_ context.Context, item *model.MediaItem) (string, error) {
	if item.LogoPath == "" {
		return "", nil
	}
	return p.artworkURL(fmt.Sprintf("/api/v1/media/%s/logo", item.ID), item.ImportSignature), nil
}
