package playback

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/provider"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/stretchr/testify/require"
)

type stubProvider struct{ url string }

func (s stubProvider) ID() string             { return "s3x" }
func (s stubProvider) Type() string           { return "s3" }
func (s stubProvider) SupportsRedirect() bool { return false }
func (s stubProvider) StreamURL(_ context.Context, _ *model.MediaItem) (string, error) {
	return s.url, nil
}
func (s stubProvider) ActorThumbURL(_ context.Context, _ *model.MediaItem, _ string) (string, error) {
	return "", nil
}

func (s stubProvider) PosterURL(_ context.Context, _ *model.MediaItem) (string, error) {
	return "", nil
}
func (s stubProvider) BackdropURL(_ context.Context, _ *model.MediaItem) (string, error) {
	return "", nil
}
func (s stubProvider) LogoURL(_ context.Context, _ *model.MediaItem) (string, error) {
	return "", nil
}

func newPlaybackTestService(t *testing.T, cfg Config) (*Service, *repository.LibraryRepository) {
	t.Helper()
	db, err := repository.Open(filepath.Join(t.TempDir(), "test.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	libRepo := repository.NewLibraryRepository(db)
	return NewService(cfg, libRepo, provider.NewRegistry(), nil), libRepo
}

func createPlaybackLib(t *testing.T, libRepo *repository.LibraryRepository, source string) string {
	t.Helper()
	lib := &model.Library{Name: "L", Type: "mixed", ProviderID: "local", SourcePath: source, MetadataSource: "nfo"}
	require.NoError(t, libRepo.Create(context.Background(), lib))
	return lib.ID
}

func writePlaybackFile(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("media-bytes"), 0o644))
}

func writeFakePlayer(t *testing.T, dir, argvFile string) string {
	t.Helper()
	script := filepath.Join(dir, "fakempv")
	content := "#!/bin/sh\nprintf '%s\n' \"$@\" > '" + argvFile + "'\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))
	return script
}

func TestLaunch_LocalConfiguredFakePlayer(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "movie.mkv")
	writePlaybackFile(t, file)
	argvFile := filepath.Join(t.TempDir(), "argv.txt")
	script := writeFakePlayer(t, t.TempDir(), argvFile)

	svc, libRepo := newPlaybackTestService(t, Config{Command: script})
	libID := createPlaybackLib(t, libRepo, root)
	item := &model.MediaItem{
		ID: "m1", Type: "movie", Title: "M", FilePath: file, PrimaryPath: file,
		RootPath: root, ProviderID: "local", LibraryID: libID, Status: "available",
	}

	result, err := svc.Launch(context.Background(), item, "", 120)
	require.NoError(t, err)
	require.Equal(t, "mpv", result.Player)
	require.Equal(t, 120, result.Position)

	var lines []string
	require.Eventually(t, func() bool {
		data, readErr := os.ReadFile(argvFile)
		if readErr != nil {
			return false
		}
		lines = strings.Split(strings.TrimSpace(string(data)), "\n")
		return len(lines) > 0 && lines[len(lines)-1] == file
	}, 5*time.Second, 10*time.Millisecond)
	require.Contains(t, lines, "--start=120")
	require.Contains(t, lines, "--sub-auto=fuzzy")
	require.Contains(t, lines, "--")
}

func TestLaunchResolvedURL(t *testing.T) {
	argvFile := filepath.Join(t.TempDir(), "argv.txt")
	script := writeFakePlayer(t, t.TempDir(), argvFile)
	svc, _ := newPlaybackTestService(t, Config{Command: script})
	target := LaunchTarget{Kind: TargetURL, Value: "https://media.example/movie.mkv?sig=x"}

	result, err := svc.LaunchResolved(target, "", 120)
	require.NoError(t, err)
	require.Equal(t, 120, result.Position)
	require.Eventually(t, func() bool {
		data, readErr := os.ReadFile(argvFile)
		return readErr == nil && strings.Contains(string(data), target.Value)
	}, 5*time.Second, 10*time.Millisecond)
}

func TestLaunch_PathOutsideRootsDenied(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "evil.mkv")
	writePlaybackFile(t, outside)

	svc, libRepo := newPlaybackTestService(t, Config{})
	libID := createPlaybackLib(t, libRepo, root)
	item := &model.MediaItem{
		ID: "m1", Type: "movie", Title: "M", FilePath: outside, PrimaryPath: outside,
		RootPath: root, ProviderID: "local", LibraryID: libID, Status: "available",
	}

	_, err := svc.Launch(context.Background(), item, "", 0)
	require.True(t, IsPathNotAllowed(err), "err=%v", err)
}

func TestLaunch_ShowAndMissingRejected(t *testing.T) {
	root := t.TempDir()
	svc, libRepo := newPlaybackTestService(t, Config{})
	libID := createPlaybackLib(t, libRepo, root)

	show := &model.MediaItem{ID: "s1", Type: "show", Title: "S", ProviderID: "local", LibraryID: libID, Status: "available"}
	_, err := svc.Launch(context.Background(), show, "", 0)
	require.True(t, IsNotPlayable(err), "err=%v", err)

	missing := &model.MediaItem{
		ID: "m1", Type: "movie", Title: "M", FilePath: filepath.Join(root, "gone.mkv"),
		PrimaryPath: filepath.Join(root, "gone.mkv"), RootPath: root,
		ProviderID: "local", LibraryID: libID, Status: "available",
	}
	_, err = svc.Launch(context.Background(), missing, "", 0)
	require.True(t, IsFileNotFound(err), "err=%v", err)
}

func TestLaunch_RequestedPlayerNotFound(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "movie.mkv")
	writePlaybackFile(t, file)

	svc, libRepo := newPlaybackTestService(t, Config{})
	isolateWellKnown(t)
	svc.goos = "linux"
	svc.appDirs = []string{}
	svc.lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	libID := createPlaybackLib(t, libRepo, root)
	item := &model.MediaItem{
		ID: "m1", Type: "movie", Title: "M", FilePath: file, PrimaryPath: file,
		RootPath: root, ProviderID: "local", LibraryID: libID, Status: "available",
	}

	_, err := svc.Launch(context.Background(), item, "vlc", 0)
	require.True(t, IsPlayerNotFound(err), "err=%v", err)
}

func TestLaunch_GenericOpenerRejectedForURLTarget(t *testing.T) {
	svc, libRepo := newPlaybackTestService(t, Config{})
	_ = libRepo
	svc.registry = provider.NewRegistry()
	svc.registry.Register(stubProvider{url: "https://example.com/movie.mkv?sig=x"})
	svc.lookPath = func(name string) (string, error) {
		if name == "xdg-open" {
			return "/usr/bin/xdg-open", nil
		}
		return "", exec.ErrNotFound
	}
	item := &model.MediaItem{
		ID: "m1", Type: "movie", Title: "M", FilePath: "movie.mkv",
		ProviderID: "s3x", Status: "available",
	}

	_, err := svc.Launch(context.Background(), item, "generic", 0)
	require.True(t, IsPlayerNotFound(err), "err=%v", err)
}

func TestBuildArgs(t *testing.T) {
	target := LaunchTarget{Kind: TargetPath, Value: "/media/movie.mkv"}

	mpv := &resolvedDriver{id: "mpv", kind: "mpv", binary: "mpv", startSupported: true}
	require.Equal(t, []string{"--sub-auto=fuzzy", "--", "/media/movie.mkv"}, buildArgs(mpv, target, 0, nil))
	require.Equal(t, []string{"--start=90", "--sub-auto=fuzzy", "--", "/media/movie.mkv"}, buildArgs(mpv, target, 90, nil))

	vlc := &resolvedDriver{id: "vlc", kind: "vlc", binary: "vlc", startSupported: true}
	require.Equal(t, []string{"--start-time=90", "--", "/media/movie.mkv"}, buildArgs(vlc, target, 90, nil))

	iina := &resolvedDriver{id: "iina", kind: "iina", binary: "/Applications/IINA.app/Contents/MacOS/iina-cli", startSupported: true}
	require.Equal(t, []string{"--no-stdin", "/media/movie.mkv"}, buildArgs(iina, target, 0, nil))
	require.Equal(t, []string{"--no-stdin", "--mpv-start=90s", "/media/movie.mkv"}, buildArgs(iina, target, 90, nil))

	generic := &resolvedDriver{id: "generic", kind: "generic", binary: "xdg-open"}
	require.Equal(t, []string{"/media/movie.mkv"}, buildArgs(generic, target, 90, nil))

	configured := &resolvedDriver{id: "configured", kind: "configured", binary: "/usr/bin/myplayer"}
	require.Equal(t, []string{"--foo", "/media/movie.mkv", "--bar"}, buildArgs(configured, target, 90, []string{"--foo", "{target}", "--bar"}))
}

func TestDrivers_Detection(t *testing.T) {
	svc, _ := newPlaybackTestService(t, Config{})
	svc.goos = "linux"
	svc.appDirs = []string{}
	svc.lookPath = func(name string) (string, error) {
		if name == "mpv" {
			return "/usr/bin/mpv", nil
		}
		return "", exec.ErrNotFound
	}

	infos := svc.Drivers()
	var mpvInfo, vlcInfo *DriverInfo
	for i := range infos {
		switch infos[i].ID {
		case "mpv":
			mpvInfo = &infos[i]
		case "vlc":
			vlcInfo = &infos[i]
		}
	}
	require.NotNil(t, mpvInfo)
	require.True(t, mpvInfo.Found)
	require.True(t, mpvInfo.StartSupported)
	require.NotNil(t, vlcInfo)
	require.False(t, vlcInfo.Found)
}

func isolateWellKnown(t *testing.T) {
	t.Helper()
	origMPV, origVLC := wellKnownMPV, wellKnownVLC
	wellKnownMPV, wellKnownVLC = nil, nil
	t.Cleanup(func() {
		wellKnownMPV, wellKnownVLC = origMPV, origVLC
	})
}

func writeFakeApp(t *testing.T, appsDir, appName, execName, argvFile string) string {
	t.Helper()
	execPath := filepath.Join(appsDir, appName, "Contents", "MacOS", execName)
	require.NoError(t, os.MkdirAll(filepath.Dir(execPath), 0o755))
	content := "#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" > '" + argvFile + "'\n"
	require.NoError(t, os.WriteFile(execPath, []byte(content), 0o755))
	return execPath
}

func darwinDetectService(t *testing.T, cfg Config, appsDir string) *Service {
	t.Helper()
	svc, _ := newPlaybackTestService(t, cfg)
	svc.goos = "darwin"
	svc.appDirs = []string{appsDir}
	svc.lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	return svc
}

func driverByID(infos []DriverInfo, id string) *DriverInfo {
	for i := range infos {
		if infos[i].ID == id {
			return &infos[i]
		}
	}
	return nil
}

func TestDrivers_DarwinBundles(t *testing.T) {
	isolateWellKnown(t)
	apps := t.TempDir()
	iinaBin := writeFakeApp(t, apps, "IINA.app", "iina-cli", filepath.Join(t.TempDir(), "iina-argv.txt"))
	vlcBin := writeFakeApp(t, apps, "VLC.app", "VLC", filepath.Join(t.TempDir(), "vlc-argv.txt"))

	svc := darwinDetectService(t, Config{}, apps)
	infos := svc.Drivers()

	iinaInfo := driverByID(infos, "iina")
	require.NotNil(t, iinaInfo)
	require.True(t, iinaInfo.Found)
	require.True(t, iinaInfo.StartSupported)
	require.Equal(t, "IINA", iinaInfo.Name)

	vlcInfo := driverByID(infos, "vlc")
	require.NotNil(t, vlcInfo)
	require.True(t, vlcInfo.Found)
	require.True(t, vlcInfo.StartSupported)

	iina, ok := svc.detectByKind("iina")
	require.True(t, ok)
	require.Equal(t, iinaBin, iina.binary)

	vlc, ok := svc.detectByKind("vlc")
	require.True(t, ok)
	require.Equal(t, vlcBin, vlc.binary)
}

func TestDrivers_DarwinBundleRequiresExecutable(t *testing.T) {
	isolateWellKnown(t)
	apps := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(apps, "IINA.app"), 0o755))

	svc := darwinDetectService(t, Config{}, apps)
	_, ok := svc.detectByKind("iina")
	require.False(t, ok)
}

func TestDrivers_DarwinHomeApplications(t *testing.T) {
	isolateWellKnown(t)
	if bundleDirExists("/Applications/IINA.app") {
		t.Skip("system IINA would outrank the home bundle")
	}
	home := t.TempDir()
	userApps := filepath.Join(home, "Applications")
	iinaBin := writeFakeApp(t, userApps, "IINA.app", "iina-cli", filepath.Join(t.TempDir(), "iina-argv.txt"))

	svc, _ := newPlaybackTestService(t, Config{})
	svc.goos = "darwin"
	svc.homeDir = func() (string, error) { return home, nil }
	svc.lookPath = func(string) (string, error) { return "", exec.ErrNotFound }

	require.Contains(t, svc.applicationDirs(), userApps)
	iina, ok := svc.detectByKind("iina")
	require.True(t, ok)
	require.Equal(t, iinaBin, iina.binary)
}

func TestDetectConfigured_AppBundle(t *testing.T) {
	isolateWellKnown(t)
	apps := t.TempDir()
	iinaApp := filepath.Join(apps, "IINA.app")
	iinaBin := writeFakeApp(t, apps, "IINA.app", "iina-cli", filepath.Join(t.TempDir(), "iina-argv.txt"))

	svc := darwinDetectService(t, Config{Command: iinaApp}, apps)
	d, ok := svc.detectConfigured()
	require.True(t, ok)
	require.Equal(t, "iina", d.kind)
	require.Equal(t, iinaBin, d.binary)
	require.Equal(t, "IINA", d.name)
}

func TestDetectConfigured_IINACommandUsesBundle(t *testing.T) {
	isolateWellKnown(t)
	apps := t.TempDir()
	iinaBin := writeFakeApp(t, apps, "IINA.app", "iina-cli", filepath.Join(t.TempDir(), "iina-argv.txt"))

	svc := darwinDetectService(t, Config{Command: "iina"}, apps)
	d, ok := svc.detectConfigured()
	require.True(t, ok)
	require.Equal(t, iinaBin, d.binary)
}

func TestLaunch_DarwinIINABundle(t *testing.T) {
	isolateWellKnown(t)
	root := t.TempDir()
	file := filepath.Join(root, "movie.mkv")
	writePlaybackFile(t, file)
	argvFile := filepath.Join(t.TempDir(), "argv.txt")
	apps := t.TempDir()
	writeFakeApp(t, apps, "IINA.app", "iina-cli", argvFile)

	svc, libRepo := newPlaybackTestService(t, Config{})
	svc.goos = "darwin"
	svc.appDirs = []string{apps}
	svc.lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	libID := createPlaybackLib(t, libRepo, root)
	item := &model.MediaItem{
		ID: "m1", Type: "movie", Title: "M", FilePath: file, PrimaryPath: file,
		RootPath: root, ProviderID: "local", LibraryID: libID, Status: "available",
	}

	result, err := svc.Launch(context.Background(), item, "", 90)
	require.NoError(t, err)
	require.Equal(t, "IINA", result.Player)
	require.Equal(t, 90, result.Position)

	var lines []string
	require.Eventually(t, func() bool {
		data, readErr := os.ReadFile(argvFile)
		if readErr != nil {
			return false
		}
		lines = strings.Split(strings.TrimSpace(string(data)), "\n")
		return len(lines) > 0 && lines[len(lines)-1] == file
	}, 5*time.Second, 10*time.Millisecond)
	require.Contains(t, lines, "--no-stdin")
	require.Contains(t, lines, "--mpv-start=90s")
}

func TestLaunch_DarwinVLCBundle(t *testing.T) {
	isolateWellKnown(t)
	root := t.TempDir()
	file := filepath.Join(root, "movie.mkv")
	writePlaybackFile(t, file)
	argvFile := filepath.Join(t.TempDir(), "argv.txt")
	apps := t.TempDir()
	writeFakeApp(t, apps, "VLC.app", "VLC", argvFile)

	svc, libRepo := newPlaybackTestService(t, Config{})
	svc.goos = "darwin"
	svc.appDirs = []string{apps}
	svc.lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	libID := createPlaybackLib(t, libRepo, root)
	item := &model.MediaItem{
		ID: "m1", Type: "movie", Title: "M", FilePath: file, PrimaryPath: file,
		RootPath: root, ProviderID: "local", LibraryID: libID, Status: "available",
	}

	result, err := svc.Launch(context.Background(), item, "vlc", 45)
	require.NoError(t, err)
	require.Equal(t, "VLC", result.Player)
	require.Equal(t, 45, result.Position)

	var lines []string
	require.Eventually(t, func() bool {
		data, readErr := os.ReadFile(argvFile)
		if readErr != nil {
			return false
		}
		lines = strings.Split(strings.TrimSpace(string(data)), "\n")
		return len(lines) > 0 && lines[len(lines)-1] == file
	}, 5*time.Second, 10*time.Millisecond)
	require.Contains(t, lines, "--start-time=45")
	require.Contains(t, lines, "--")
}

func TestLaunch_URLTargetWithoutCLIPlayerNotFound(t *testing.T) {
	isolateWellKnown(t)
	svc, _ := newPlaybackTestService(t, Config{})
	svc.goos = "darwin"
	svc.appDirs = []string{t.TempDir()}
	svc.lookPath = func(name string) (string, error) {
		if name == "open" {
			return "/usr/bin/open", nil
		}
		return "", exec.ErrNotFound
	}

	_, err := svc.LaunchResolved(LaunchTarget{Kind: TargetURL, Value: "https://media.example/movie.mkv"}, "", 0)
	require.True(t, IsPlayerNotFound(err), "err=%v", err)
}
