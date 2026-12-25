package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/playback"
	"github.com/fyom-org/fyom/internal/provider"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/fyom-org/fyom/internal/service"
	"github.com/fyom-org/fyom/pkg/presign"
)

// ResolvePlaybackSource returns the playable source for the embedded
// desktop player: a validated absolute local file path for local
// providers, or a presigned stream URL otherwise. Resolution reuses
// playback.Service, so roots validation and long-lived presigning
// match external-player launches exactly. The returned value never
// leaves the desktop process.
//
// Callers must have already authorized the item for the current user
// (the native detail page is loaded through the permission-filtered
// API, so reachable IDs are authorized by construction).
func (r *DesktopRuntime) ResolvePlaybackSource(ctx context.Context, itemID string) (string, error) {
	if r == nil || r.db == nil {
		return "", fmt.Errorf("desktop runtime not initialized")
	}
	item, err := repository.NewMediaRepository(r.db).Get(ctx, itemID)
	if err != nil {
		return "", err
	}
	if item == nil {
		return "", fmt.Errorf("media item not found: %s", itemID)
	}
	target, err := r.playbackService(ctx).ResolveTarget(ctx, item)
	if err != nil {
		return "", err
	}
	return target.Value, nil
}

var subtitleExts = map[string]bool{
	".ass": true, ".ssa": true, ".srt": true, ".vtt": true, ".sup": true,
}

// matchExternalSubtitles returns the subtitle filenames in names that
// belong to this exact media file: same directory stem followed by a
// dot separator (group/language tags allowed). The dot boundary is
// what keeps S1E10 files out of S1E1's list, unlike mpv's fuzzy
// prefix matching.
func matchExternalSubtitles(mediaPath string, names []string) []string {
	base := filepath.Base(mediaPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	out := []string{}
	for _, name := range names {
		if name == base {
			continue
		}
		dot := strings.LastIndex(name, ".")
		if dot == -1 {
			continue
		}
		if !subtitleExts[strings.ToLower(name[dot:])] {
			continue
		}
		if strings.HasPrefix(name, stem+".") {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// ResolveSubtitleFiles lists external subtitle files belonging to
// the item's local media file, using the same Jellyfin-style parsing
// as the web player's sidecar listing (language/default flags), plus
// any .sup sidecars the web formats exclude but libmpv can play.
// Remote (URL) targets have no sidecar files and return nil.
func (r *DesktopRuntime) ResolveSubtitleFiles(ctx context.Context, itemID string) ([]client.SubtitleFile, error) {
	src, err := r.ResolvePlaybackSource(ctx, itemID)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(src) {
		return nil, nil
	}
	dir := filepath.Dir(src)
	base := filepath.Base(src)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	subs := service.FindExternalSubtitles(dir, stem)
	out := make([]client.SubtitleFile, 0, len(subs))
	seen := make(map[string]bool, len(subs))
	for _, sub := range subs {
		out = append(out, client.SubtitleFile{
			Path:            sub.Path,
			FileName:        sub.FileName,
			Language:        sub.Language,
			Title:           sub.Title,
			Default:         sub.Default,
			Forced:          sub.Forced,
			HearingImpaired: sub.HearingImpaired,
		})
		seen[sub.Path] = true
	}
	entries, err := os.ReadDir(dir)
	if err == nil {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
		for _, name := range matchExternalSubtitles(src, names) {
			full := filepath.Join(dir, name)
			if !seen[full] && strings.HasSuffix(strings.ToLower(name), ".sup") {
				out = append(out, client.SubtitleFile{Path: full})
			}
		}
	}
	return out, nil
}

// playbackService builds the playback service with a provider
// registry mirroring server.New (local provider plus enabled
// database providers).
func (r *DesktopRuntime) playbackService(ctx context.Context) *playback.Service {
	signer := presign.NewSigner(r.cfg.Auth.JWTSecret, int64(r.cfg.Auth.PresignExpiry)*3600)

	reg := provider.NewRegistry()
	reg.Register(provider.NewLocalProvider(signer))

	providerRepo := repository.NewProviderRepository(r.db)
	if err := providerRepo.EnsureLocalProvider(ctx); err != nil {
		r.logger.Warn("failed to ensure local provider", "err", err)
	}
	if records, err := providerRepo.ListEnabled(ctx); err != nil {
		r.logger.Warn("failed to load providers from database", "err", err)
	} else {
		for _, rec := range records {
			if rec.ID == "local" {
				continue
			}
			p, err := provider.FromRecord(rec, signer)
			if err != nil {
				r.logger.Warn("skipping provider", "provider_id", rec.ID, "err", err)
				continue
			}
			reg.Register(p)
		}
	}

	return playback.NewService(r.playerCfg, repository.NewLibraryRepository(r.db), reg, r.logger)
}
