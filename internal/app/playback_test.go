package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/playback"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolvePlaybackSourceLocal(t *testing.T) {
	ctx := context.Background()
	rt, err := NewDesktopRuntime(ctx, t.TempDir()+"/test.db", "", "")
	if err != nil {
		t.Skipf("could not create desktop runtime: %v", err)
	}
	defer func() { _ = rt.Shutdown(ctx) }()

	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mkv")
	require.NoError(t, os.WriteFile(clip, []byte("fake"), 0o644))

	libRepo := repository.NewLibraryRepository(rt.db)
	require.NoError(t, libRepo.Create(ctx, &model.Library{
		ID: "lib1", Name: "Movies", Type: "movie", ProviderID: "local",
		SourcePath: dir, MetadataSource: "filename",
	}))

	mediaRepo := repository.NewMediaRepository(rt.db)
	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "m1", Type: "movie", Title: "Clip", FilePath: clip,
		LibraryID: "lib1", ProviderID: "local", Status: "available",
	}))
	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "m2", Type: "movie", Title: "Gone", FilePath: filepath.Join(dir, "gone.mkv"),
		LibraryID: "lib1", ProviderID: "local", Status: "available",
	}))

	src, err := rt.ResolvePlaybackSource(ctx, "m1")
	require.NoError(t, err)
	want, err := filepath.EvalSymlinks(clip)
	require.NoError(t, err)
	assert.Equal(t, want, src)

	sidecar := filepath.Join(dir, "clip.zh.[Group].default.forced.sdh.ass")
	require.NoError(t, os.WriteFile(sidecar, []byte("fake"), 0o644))
	subs, err := rt.ResolveSubtitleFiles(ctx, "m1")
	require.NoError(t, err)
	assert.Equal(t, []client.SubtitleFile{{
		Path:            sidecar,
		FileName:        "clip.zh.[Group].default.forced.sdh.ass",
		Language:        "zh",
		Title:           "[Group]",
		Default:         true,
		Forced:          true,
		HearingImpaired: true,
	}}, subs)

	_, err = rt.ResolvePlaybackSource(ctx, "m2")
	assert.True(t, playback.IsFileNotFound(err), "err=%v", err)

	_, err = rt.ResolvePlaybackSource(ctx, "nope")
	assert.Error(t, err)
}

func TestDesktopExternalPlayEpisodeFullStack(t *testing.T) {
	ctx := context.Background()
	rt, err := NewDesktopRuntime(ctx, t.TempDir()+"/test.db", "", "")
	if err != nil {
		t.Skipf("could not create desktop runtime: %v", err)
	}
	defer func() { _ = rt.Shutdown(ctx) }()

	dir := t.TempDir()
	clip := filepath.Join(dir, "ep.mkv")
	require.NoError(t, os.WriteFile(clip, []byte("fake"), 0o644))

	argvFile := filepath.Join(t.TempDir(), "argv.txt")
	fakeBin := t.TempDir()
	script := "#!/bin/sh\nfor a in \"$@\"; do echo \"$a\" >> " + argvFile + "\ndone\n"
	require.NoError(t, os.WriteFile(filepath.Join(fakeBin, "mpv"), []byte(script), 0o755))
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	libRepo := repository.NewLibraryRepository(rt.db)
	require.NoError(t, libRepo.Create(ctx, &model.Library{
		ID: "lib1", Name: "Shows", Type: "show", ProviderID: "local",
		SourcePath: dir, MetadataSource: "filename",
	}))

	mediaRepo := repository.NewMediaRepository(rt.db)
	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "show1", Type: "show", Title: "Series",
		LibraryID: "lib1", ProviderID: "local", Status: "available",
	}))
	season, episode := 1, 1
	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "ep1", Type: "episode", Title: "Ep 1", FilePath: clip, ParentID: "show1",
		Season: &season, Episode: &episode,
		LibraryID: "lib1", ProviderID: "local", Status: "available",
	}))

	c := client.NewInProcess(rt.HTTPHandler())
	_, err = c.Register(ctx, "alice123", "secret123")
	require.NoError(t, err)
	_, err = c.Login(ctx, "alice123", "secret123")
	require.NoError(t, err)
	require.NotEmpty(t, c.Token())

	res, err := c.ExternalPlay(ctx, "ep1", "")
	require.NoError(t, err, "external play episode")
	assert.True(t, res.Launched)

	require.Eventually(t, func() bool {
		data, err := os.ReadFile(argvFile)
		return err == nil && strings.Contains(string(data), clip)
	}, 5*time.Second, 10*time.Millisecond)

	_, err = c.ExternalPlay(ctx, "show1", "")
	require.Error(t, err, "external play of the show itself must be rejected")
}
