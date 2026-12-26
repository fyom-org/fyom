package provider

import (
	"context"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/pkg/presign"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalProviderArtworkURLsUseVersionAndHourBucket(t *testing.T) {
	signer := presign.NewSigner("test-secret", 86400)
	provider := NewLocalProvider(signer)
	item := &model.MediaItem{
		ID:              "m1",
		PosterPath:      "/media/poster.jpg",
		BackdropPath:    "/media/backdrop.jpg",
		LogoPath:        "/media/logo.png",
		ImportSignature: "artwork-revision",
	}

	tests := []struct {
		name     string
		wantPath string
		generate func() (string, error)
	}{
		{
			name:     "poster",
			wantPath: "/api/v1/media/m1/poster",
			generate: func() (string, error) { return provider.PosterURL(context.Background(), item) },
		},
		{
			name:     "backdrop",
			wantPath: "/api/v1/media/m1/backdrop",
			generate: func() (string, error) { return provider.BackdropURL(context.Background(), item) },
		},
		{
			name:     "logo",
			wantPath: "/api/v1/media/m1/logo",
			generate: func() (string, error) { return provider.LogoURL(context.Background(), item) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rawURL, err := tt.generate()
			require.NoError(t, err)
			parsed, err := url.Parse(rawURL)
			require.NoError(t, err)

			assert.Equal(t, tt.wantPath, parsed.Path)
			assert.Equal(t, item.ImportSignature, parsed.Query().Get("v"))
			exp, err := strconv.ParseInt(parsed.Query().Get("exp"), 10, 64)
			require.NoError(t, err)
			assert.Zero(t, exp%int64(time.Hour/time.Second))
			assert.True(t, signer.ValidateMethod("GET", parsed.Path, parsed.Query().Get("exp"), parsed.Query().Get("sig")))
		})
	}
}

func TestLocalProviderActorThumbUsesHourBucketWithoutArtworkVersion(t *testing.T) {
	signer := presign.NewSigner("test-secret", 86400)
	provider := NewLocalProvider(signer)
	item := &model.MediaItem{ID: "m1", ImportSignature: "artwork-revision"}

	rawURL, err := provider.ActorThumbURL(context.Background(), item, "/media/actors/a b.jpg")
	require.NoError(t, err)
	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)

	assert.Equal(t, "/media/actors/a b.jpg", parsed.Query().Get("file"))
	assert.False(t, parsed.Query().Has("v"))
	exp, err := strconv.ParseInt(parsed.Query().Get("exp"), 10, 64)
	require.NoError(t, err)
	assert.Zero(t, exp%int64(time.Hour/time.Second))
	assert.True(t, signer.ValidateMethod("GET", parsed.Path, parsed.Query().Get("exp"), parsed.Query().Get("sig")))
}

func TestLocalProviderArtworkURLOmitsEmptyVersion(t *testing.T) {
	provider := NewLocalProvider(presign.NewSigner("test-secret", 86400))
	item := &model.MediaItem{ID: "m1", PosterPath: "/media/poster.jpg"}

	rawURL, err := provider.PosterURL(context.Background(), item)
	require.NoError(t, err)
	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)
	assert.False(t, parsed.Query().Has("v"))
}
