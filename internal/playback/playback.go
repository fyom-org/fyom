// Package playback launches external media players for desktop
// playback. It resolves a media item to a launch target (a validated
// local file path or a presigned URL), picks a player driver, and
// starts it detached. Playback state is not tracked: fyom seeds the
// start position from its database at launch and forgets the process
// (reaping it only to avoid zombies). See
// docs/external-player-fallback.md.
package playback

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/pathguard"
	"github.com/fyom-org/fyom/internal/provider"
	"github.com/fyom-org/fyom/internal/repository"
)

// Config is the desktop-local external player configuration.
type Config struct {
	Command      string   `json:"command"`
	Args         []string `json:"args"`
	AllowedRoots []string `json:"allowedRoots"`
}

// Sentinel errors returned by Service methods; use the Is helpers to
// test them.
var (
	// ErrNotPlayable: item is a show or otherwise has no playable file.
	ErrNotPlayable = errors.New("playback: item is not playable")
	// ErrFileNotFound: media file is missing on disk or flagged missing.
	ErrFileNotFound = errors.New("playback: media file not found")
	// ErrPathNotAllowed: media path escapes the allowed roots.
	ErrPathNotAllowed = errors.New("playback: path outside allowed roots")
	// ErrPlayerNotFound: no usable external player could be resolved.
	ErrPlayerNotFound = errors.New("playback: no usable external player found")
	// ErrLaunchFailed: starting the external player process failed.
	ErrLaunchFailed = errors.New("playback: failed to start external player")
)

// IsNotPlayable reports whether err is ErrNotPlayable.
func IsNotPlayable(err error) bool { return errors.Is(err, ErrNotPlayable) }

// IsFileNotFound reports whether err is ErrFileNotFound.
func IsFileNotFound(err error) bool { return errors.Is(err, ErrFileNotFound) }

// IsPathNotAllowed reports whether err is ErrPathNotAllowed.
func IsPathNotAllowed(err error) bool { return errors.Is(err, ErrPathNotAllowed) }

// IsPlayerNotFound reports whether err is ErrPlayerNotFound.
func IsPlayerNotFound(err error) bool { return errors.Is(err, ErrPlayerNotFound) }

// IsLaunchFailed reports whether err is ErrLaunchFailed.
func IsLaunchFailed(err error) bool { return errors.Is(err, ErrLaunchFailed) }

// TargetKind distinguishes a local filesystem target from a URL target.
type TargetKind string

const (
	// TargetPath is a validated local filesystem path.
	TargetPath TargetKind = "path"
	// TargetURL is a presigned remote stream URL.
	TargetURL TargetKind = "url"
)

// LaunchTarget is the resolved playback target handed to a player.
// It never leaves the Go process.
type LaunchTarget struct {
	Kind  TargetKind
	Value string
}

// LaunchResult reports a successful launch without leaking the target.
type LaunchResult struct {
	Player   string
	Position int
}

// DriverInfo describes one selectable player driver for the UI.
type DriverInfo struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Found          bool   `json:"found"`
	StartSupported bool   `json:"start_supported"`
}

// Service resolves launch targets and starts external players.
type Service struct {
	cfg      Config
	libRepo  *repository.LibraryRepository
	registry *provider.Registry
	logger   *slog.Logger

	lookPath func(string) (string, error)
	startCmd func(name string, args ...string) *exec.Cmd
	goos     string
	homeDir  func() (string, error)
	appDirs  []string
}

// NewService creates a playback service. A nil logger falls back to
// slog.Default.
func NewService(cfg Config, libRepo *repository.LibraryRepository, registry *provider.Registry, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		cfg:      cfg,
		libRepo:  libRepo,
		registry: registry,
		logger:   logger,
		lookPath: exec.LookPath,
		startCmd: exec.Command,
		goos:     runtime.GOOS,
		homeDir:  os.UserHomeDir,
	}
}

// Drivers lists every known driver with its detection result, in
// selection order (configured command first when set).
func (s *Service) Drivers() []DriverInfo {
	infos := make([]DriverInfo, 0, 5)
	if s.cfg.Command != "" {
		d, found := s.detectConfigured()
		name := "configured"
		if found {
			name = d.name
		}
		infos = append(infos, DriverInfo{ID: "configured", Name: name, Found: found, StartSupported: foundStart(d, found)})
	}
	for _, kind := range []string{"mpv", "vlc", "iina", "generic"} {
		d, found := s.detectByKind(kind)
		info := DriverInfo{ID: kind, Found: found}
		if found {
			info.Name = d.name
			info.StartSupported = d.startSupported
		} else {
			info.Name = kind
		}
		infos = append(infos, info)
	}
	return infos
}

func foundStart(d *resolvedDriver, found bool) bool {
	if found {
		return d.startSupported
	}
	return false
}

// expiringProvider is implemented by providers that can mint
// longer-lived stream URLs for external playback.
type expiringProvider interface {
	StreamURLWithExpiry(ctx context.Context, item *model.MediaItem, ttl time.Duration) (string, error)
}

// ResolveTarget validates access-independent playback resolution for an
// already-authorized item. Callers must perform the library-access
// check before calling.
func (s *Service) ResolveTarget(ctx context.Context, item *model.MediaItem) (LaunchTarget, error) {
	if item.Type == "show" {
		return LaunchTarget{}, ErrNotPlayable
	}
	if item.Status == "missing" {
		return LaunchTarget{}, ErrFileNotFound
	}
	if item.ProviderID == "" || item.ProviderID == "local" {
		return s.resolveLocal(ctx, item)
	}
	return s.resolveURL(ctx, item)
}

func (s *Service) resolveLocal(ctx context.Context, item *model.MediaItem) (LaunchTarget, error) {
	filePath := item.PrimaryPath
	if filePath == "" {
		filePath = item.FilePath
	}
	if filePath == "" {
		return LaunchTarget{}, ErrFileNotFound
	}
	if _, err := os.Stat(filePath); err != nil {
		if os.IsNotExist(err) {
			return LaunchTarget{}, ErrFileNotFound
		}
		return LaunchTarget{}, fmt.Errorf("%w: stat: %w", ErrLaunchFailed, err)
	}

	roots := s.launchRoots(ctx, item)
	if len(roots) == 0 {
		return LaunchTarget{}, ErrPathNotAllowed
	}
	realPath, ok := pathguard.Validate(filePath, roots)
	if !ok {
		return LaunchTarget{}, ErrPathNotAllowed
	}
	if len(s.cfg.AllowedRoots) > 0 {
		if _, ok := pathguard.Validate(filePath, s.cfg.AllowedRoots); !ok {
			return LaunchTarget{}, ErrPathNotAllowed
		}
	}
	return LaunchTarget{Kind: TargetPath, Value: realPath}, nil
}

func (s *Service) launchRoots(ctx context.Context, item *model.MediaItem) []string {
	librarySource := ""
	if s.libRepo != nil {
		if item.LibraryID != "" {
			if lib, err := s.libRepo.GetByID(ctx, item.LibraryID); err == nil {
				if lib != nil {
					librarySource = lib.SourcePath
				}
			}
		}
	}
	return pathguard.LibraryRoots(librarySource, item.RootPath)
}

func (s *Service) resolveURL(ctx context.Context, item *model.MediaItem) (LaunchTarget, error) {
	if s.registry == nil {
		return LaunchTarget{}, fmt.Errorf("%w: no provider registry", ErrLaunchFailed)
	}
	p, ok := s.registry.Get(item.ProviderID)
	if !ok || p == nil {
		return LaunchTarget{}, fmt.Errorf("%w: unknown provider %q", ErrLaunchFailed, item.ProviderID)
	}
	var url string
	var err error
	if ep, isExpiring := p.(expiringProvider); isExpiring {
		url, err = ep.StreamURLWithExpiry(ctx, item, 24*time.Hour)
	} else {
		url, err = p.StreamURL(ctx, item)
	}
	if err != nil {
		return LaunchTarget{}, fmt.Errorf("%w: mint stream url: %w", ErrLaunchFailed, err)
	}
	if url == "" {
		return LaunchTarget{}, ErrFileNotFound
	}
	return LaunchTarget{Kind: TargetURL, Value: url}, nil
}

// Launch resolves the target, picks a driver (requested id, else
// configured command, else mpv, VLC, IINA, generic opener for local
// paths), starts it detached, and returns without tracking it.
func (s *Service) Launch(ctx context.Context, item *model.MediaItem, playerID string, position int) (LaunchResult, error) {
	target, err := s.ResolveTarget(ctx, item)
	if err != nil {
		return LaunchResult{}, err
	}
	return s.LaunchResolved(target, playerID, position)
}

// LaunchResolved starts a player for an already validated local path or
// presigned URL. Remote desktop clients use this to launch on their own
// machine rather than asking the server to start a process.
func (s *Service) LaunchResolved(target LaunchTarget, playerID string, position int) (LaunchResult, error) {
	driver, err := s.pickDriver(playerID, target.Kind)
	if err != nil {
		return LaunchResult{}, err
	}
	args := buildArgs(driver, target, position, s.cfg.Args)
	cmd := s.startCmd(driver.binary, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return LaunchResult{}, fmt.Errorf("%w: %w", ErrLaunchFailed, err)
	}
	go func() {
		if waitErr := cmd.Wait(); waitErr != nil {
			s.logger.Debug("external player exited", "player", driver.id, "err", waitErr)
		}
	}()
	applied := 0
	if driver.startSupported {
		if position > 0 {
			applied = position
		}
	}
	return LaunchResult{Player: driver.name, Position: applied}, nil
}
