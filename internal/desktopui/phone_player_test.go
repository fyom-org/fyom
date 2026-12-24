package desktopui

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// flakyResolver fails the first resolve (so the player falls back) and
// answers later ones (the copy and share actions resolve afresh).
type flakyResolver struct {
	mu    sync.Mutex
	calls int
	src   string
}

func (f *flakyResolver) ResolvePlaybackSource(context.Context, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.calls == 1 {
		return "", errors.New("boom")
	}
	return f.src, nil
}

func (f *flakyResolver) ResolveSubtitleFiles(context.Context, string) ([]client.SubtitleFile, error) {
	return nil, nil
}

// A phone is a client of the server: the server's external players are
// on another machine, so the phone does not offer them.
func TestPhoneHidesServerSideExternalPlayback(t *testing.T) {
	app := newTestApp()
	app.screen.phone = true
	app.SetPlaybackResolver(fakeResolver{err: errors.New("boom")})
	tt := ui.NewTester(app.View, 390, 844)
	loginAs(t, tt, "alice", "secret")

	app.router.Push("/media/m1")
	waitForText(t, tt, "A film about things.")
	if tt.HasText("Play with external player") {
		t.Fatalf("the phone detail page offers the server's external player; texts=%q", tt.Texts())
	}

	settle(tt, 60)
	app.router.Push("/play/m1")
	waitForText(t, tt, "Copy stream URL")
	waitForText(t, tt, "Open in another app")
	waitForText(t, tt, "The built-in player is unavailable for this item. Copy the stream address into a video app.")
	if tt.HasText("Open external player") {
		t.Fatalf("the phone player offers the server's external player; texts=%q", tt.Texts())
	}
}

// Copying and sharing resolve the address again: a LAN client's
// presigned URL expires, so the player's own would be stale.
func TestPhonePlayerCopiesAndSharesTheStreamAddress(t *testing.T) {
	app := newTestApp()
	app.screen.phone = true
	resolver := &flakyResolver{src: "http://192.168.1.9:27402/api/v1/media/m1/stream?token=abc"}
	app.SetPlaybackResolver(resolver)
	var copied string
	shared := make(chan string, 1)
	app.writeClipboard = func(text string) error { copied = text; return nil }
	app.shareLink = func(address string) error { shared <- address; return nil }
	tt := ui.NewTester(app.View, 390, 844)
	loginAs(t, tt, "alice", "secret")

	app.router.Push("/play/m1")
	waitForText(t, tt, "Copy stream URL")
	settle(tt, 90) // the incoming page is covered until the transition ends
	if err := tt.Click("Copy stream URL"); err != nil {
		t.Fatalf("tap copy: %v; texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Stream URL copied.")
	if copied != resolver.src {
		t.Fatalf("copied %q, want %q", copied, resolver.src)
	}

	if err := tt.Click("Open in another app"); err != nil {
		t.Fatalf("tap share: %v; texts=%q", err, tt.Texts())
	}
	var sharedWith string
	waitFor(t, tt, "the share sheet takes the address", func() bool {
		select {
		case sharedWith = <-shared:
			return true
		default:
			return false
		}
	})
	if sharedWith != resolver.src {
		t.Fatalf("shared %q, want %q", sharedWith, resolver.src)
	}
}

// The desktop keeps the external player, and does not grow the phone's
// hand-off actions.
func TestDesktopPlayerKeepsTheExternalPlayer(t *testing.T) {
	app := newTestApp()
	app.SetPlaybackResolver(fakeResolver{err: errors.New("boom")})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForText(t, tt, "Open external player")
	if tt.HasText("Copy stream URL") || tt.HasText("Open in another app") {
		t.Fatalf("the desktop player shows the phone's hand-off actions; texts=%q", tt.Texts())
	}
}

// The phone's player sheet carries the same hand-off, so the actions
// are reachable while the built-in player works.
func TestPhonePlayerSheetOffersCopyAndShare(t *testing.T) {
	requireEmbeddedPlayer(t)
	clip := filepath.Join(t.TempDir(), "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=20:size=640x360:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=20",
		"-map", "0:v", "-map", "1:a",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg clip generation failed: %v\n%s", err, out)
	}
	app := silenceEmbeddedAudio(NewApp(&zeroProgressAPI{&fakeAPI{}}, &MemoryTokenStore{}))
	app.screen.phone = true
	app.SetPlaybackResolver(fakeResolver{src: clip})
	tt := ui.NewTester(app.View, 390, 844)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForTextReal(t, tt, "0:20", 30*time.Second)

	// Wake the chrome, then open the sheet from its more button.
	tt.MoveTo(ui.Point{X: 200, Y: 400})
	settle(tt, 5)
	if err := tt.Click("Playback settings"); err != nil {
		t.Fatalf("open the player sheet: %v; texts=%q", err, tt.Texts())
	}
	waitForTextReal(t, tt, "Copy stream URL", 5*time.Second)
	waitForTextReal(t, tt, "Open in another app", 5*time.Second)
	waitForTextReal(t, tt, "Aspect ratio", 5*time.Second)
	if tt.HasText("Open external player") {
		t.Fatalf("the phone player sheet offers the server's external player; texts=%q", tt.Texts())
	}
}
