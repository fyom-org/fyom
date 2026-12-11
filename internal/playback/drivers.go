package playback

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// resolvedDriver is a detected player ready to launch.
type resolvedDriver struct {
	id             string
	name           string
	kind           string // mpv, vlc, iina, generic, configured
	binary         string
	startSupported bool
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

func (s *Service) lookPathOK(name string) (string, bool) {
	p, err := s.lookPath(name)
	if err == nil {
		return p, true
	}
	return "", false
}

var wellKnownMPV = []string{"/opt/homebrew/bin/mpv", "/usr/local/bin/mpv", `C:\Program Files\mpv\mpv.exe`}
var wellKnownVLC = []string{"/opt/homebrew/bin/vlc", "/usr/local/bin/vlc", `C:\Program Files\VideoLAN\VLC\vlc.exe`}

func (s *Service) detectByKind(kind string) (*resolvedDriver, bool) {
	switch kind {
	case "mpv":
		if p, ok := s.lookPathOK("mpv"); ok {
			return &resolvedDriver{id: "mpv", name: "mpv", kind: "mpv", binary: p, startSupported: true}, true
		}
		for _, cand := range wellKnownMPV {
			if fileExists(cand) {
				return &resolvedDriver{id: "mpv", name: "mpv", kind: "mpv", binary: cand, startSupported: true}, true
			}
		}
	case "vlc":
		if p, ok := s.lookPathOK("vlc"); ok {
			return &resolvedDriver{id: "vlc", name: "VLC", kind: "vlc", binary: p, startSupported: true}, true
		}
		for _, cand := range wellKnownVLC {
			if fileExists(cand) {
				return &resolvedDriver{id: "vlc", name: "VLC", kind: "vlc", binary: cand, startSupported: true}, true
			}
		}
	case "iina":
		if runtime.GOOS == "darwin" {
			if fileExists("/Applications/IINA.app") {
				return &resolvedDriver{id: "iina", name: "IINA", kind: "iina", binary: "open", startSupported: true}, true
			}
		}
	case "generic":
		if bin, ok := s.openerBinary(); ok {
			return &resolvedDriver{id: "generic", name: "System opener", kind: "generic", binary: bin}, true
		}
	}
	return nil, false
}

func (s *Service) openerBinary() (string, bool) {
	switch runtime.GOOS {
	case "windows":
		if p, ok := s.lookPathOK("explorer.exe"); ok {
			return p, true
		}
		windir := os.Getenv("WINDIR")
		if windir != "" {
			cand := filepath.Join(windir, "explorer.exe")
			if fileExists(cand) {
				return cand, true
			}
		}
		return "", false
	case "darwin":
		return s.lookPathOK("open")
	default:
		return s.lookPathOK("xdg-open")
	}
}

func inferKind(command string) string {
	base := strings.ToLower(filepath.Base(command))
	if strings.Contains(base, "iina") {
		return "iina"
	}
	if strings.Contains(base, "vlc") {
		return "vlc"
	}
	if strings.Contains(base, "mpv") {
		return "mpv"
	}
	return "configured"
}

func driverDisplayName(kind, command string) string {
	switch kind {
	case "mpv":
		return "mpv"
	case "vlc":
		return "VLC"
	case "iina":
		return "IINA"
	case "generic":
		return "System opener"
	}
	return filepath.Base(command)
}

// detectConfigured resolves the user-configured command, if any. The
// driver kind (and therefore argv dialect) is inferred from the binary
// basename; unknown commands launch with plain appended target.
func (s *Service) detectConfigured() (*resolvedDriver, bool) {
	if s.cfg.Command == "" {
		return nil, false
	}
	kind := inferKind(s.cfg.Command)
	binary := s.cfg.Command
	if kind == "iina" {
		binary = "open"
	} else if strings.ContainsRune(s.cfg.Command, filepath.Separator) {
		if !fileExists(s.cfg.Command) {
			return nil, false
		}
	} else {
		p, ok := s.lookPathOK(s.cfg.Command)
		if !ok {
			return nil, false
		}
		binary = p
	}
	startSupported := kind == "mpv" || kind == "vlc" || kind == "iina"
	return &resolvedDriver{
		id:             "configured",
		name:           driverDisplayName(kind, s.cfg.Command),
		kind:           kind,
		binary:         binary,
		startSupported: startSupported,
	}, true
}

func (s *Service) pickDriver(playerID string, targetKind TargetKind) (*resolvedDriver, error) {
	if playerID != "" {
		if playerID == "configured" {
			d, ok := s.detectConfigured()
			if !ok {
				return nil, ErrPlayerNotFound
			}
			return d, nil
		}
		d, ok := s.detectByKind(playerID)
		if !ok {
			return nil, ErrPlayerNotFound
		}
		if d.kind == "generic" {
			if targetKind != TargetPath {
				return nil, ErrPlayerNotFound
			}
		}
		return d, nil
	}
	if s.cfg.Command != "" {
		d, ok := s.detectConfigured()
		if !ok {
			return nil, ErrPlayerNotFound
		}
		return d, nil
	}
	for _, kind := range []string{"mpv", "vlc", "iina"} {
		if d, ok := s.detectByKind(kind); ok {
			return d, nil
		}
	}
	if targetKind == TargetPath {
		if d, ok := s.detectByKind("generic"); ok {
			return d, nil
		}
	}
	return nil, ErrPlayerNotFound
}

// buildArgs assembles the argv for a launch. Configured args undergo
// {target} substitution; driver flags (start offset, subtitle
// auto-discovery) come first, then configured args, then the target
// (after a -- separator for mpv/VLC when not substituted).
func buildArgs(d *resolvedDriver, target LaunchTarget, position int, cfgArgs []string) []string {
	processed := make([]string, 0, len(cfgArgs))
	substituted := false
	for _, a := range cfgArgs {
		if a == "{target}" {
			processed = append(processed, target.Value)
			substituted = true
		} else {
			processed = append(processed, a)
		}
	}

	var flags []string
	switch d.kind {
	case "mpv":
		if position > 0 {
			flags = append(flags, "--start=+"+strconv.Itoa(position)+"s")
		}
		flags = append(flags, "--sub-auto=fuzzy")
		if !substituted {
			flags = append(flags, "--")
		}
	case "vlc":
		if position > 0 {
			flags = append(flags, "--start-time="+strconv.Itoa(position))
		}
		if !substituted {
			flags = append(flags, "--")
		}
	case "iina":
		if position > 0 {
			flags = append(flags, "--mpv-start="+strconv.Itoa(position)+"s")
		}
	}

	args := append(flags, processed...)
	if !substituted {
		args = append(args, target.Value)
	}
	if d.kind == "iina" {
		out := make([]string, 0, 3+len(args))
		out = append(out, "-a", "IINA", "--args")
		out = append(out, args...)
		return out
	}
	return args
}
