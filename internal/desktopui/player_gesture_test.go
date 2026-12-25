package desktopui

import (
	"image"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo/ui"
)

// maxLuma is the brightest pixel in r, which tells whether a dimming
// overlay covers the video.
func maxLuma(img *image.RGBA, r image.Rectangle) uint32 {
	var maxL uint32
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			l := uint32(c.R) + uint32(c.G) + uint32(c.B)
			if l > maxL {
				maxL = l
			}
		}
	}
	return maxL
}

// TestEmbeddedTouchGestures drives the real player with a touch
// pointer: a horizontal swipe seeks, a right-half vertical swipe
// changes the volume, a left-half one dims the picture, a long press
// boosts playback, and none of them toggles pause.
func TestEmbeddedTouchGestures(t *testing.T) {
	requireEmbeddedPlayer(t)
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mkv")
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
	players := &openedPlayers{}
	app.onPlayerOpen = players.add
	app.SetPlaybackResolver(fakeResolver{src: clip})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForTextReal(t, tt, "0:20", 30*time.Second)
	player := players.last()
	if player == nil {
		t.Fatal("no embedded player")
	}
	waitSnap := func(what string, cond func(mpvplayer.Snapshot) bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if cond(player.Snapshot()) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		s := player.Snapshot()
		t.Fatalf("%s: paused=%v position=%v volume=%v speed=%v", what, s.Paused, s.Position, s.Volume, s.Speed)
	}
	if err := player.Pause(); err != nil {
		t.Fatalf("pause: %v", err)
	}
	waitSnap("paused", func(s mpvplayer.Snapshot) bool { return s.Paused })
	tt.UsePointer(ui.PointerTouch, 0.5)

	// A horizontal swipe seeks by the swept fraction of the duration
	// (400/1100 of 20s) and does not toggle playback.
	tt.Drag(ui.Point{X: 400, Y: 400}, ui.Point{X: 800, Y: 400})
	waitSnap("horizontal swipe seeks forward", func(s mpvplayer.Snapshot) bool {
		sec := s.Position.Seconds()
		return sec > 5.5 && sec < 9
	})
	if !player.Snapshot().Paused {
		t.Fatalf("a swipe must not resume playback")
	}
	if !tt.HasText("Seek") {
		t.Fatalf("the seek indicator is missing; texts=%q", tt.Texts())
	}

	// A left-half vertical swipe dims the picture; the overlay's
	// pixels say so.
	before := maxLuma(tt.Image(), image.Rect(80, 120, 400, 600))
	tt.Drag(ui.Point{X: 250, Y: 300}, ui.Point{X: 250, Y: 460})
	after := maxLuma(tt.Image(), image.Rect(80, 120, 400, 600))
	if before < 60 {
		t.Fatalf("the video is too dark to test dimming: max luma %d", before)
	}
	if after >= before/2 {
		t.Fatalf("a left-half swipe down must dim the video: luma %d -> %d", before, after)
	}
	if !tt.HasText("Brightness") || !tt.HasText("15%") {
		t.Fatalf("the brightness indicator is missing; texts=%q", tt.Texts())
	}

	// A right-half vertical swipe changes the volume.
	if err := player.SetVolume(50); err != nil {
		t.Fatalf("set volume: %v", err)
	}
	waitSnap("volume 50", func(s mpvplayer.Snapshot) bool { return s.Volume >= 49 && s.Volume <= 51 })
	tt.Drag(ui.Point{X: 800, Y: 400}, ui.Point{X: 800, Y: 480})
	waitSnap("right-half swipe down lowers the volume", func(s mpvplayer.Snapshot) bool { return s.Volume <= 1 })
	if !tt.HasText("Volume") || !tt.HasText("0%") {
		t.Fatalf("the volume indicator is missing; texts=%q", tt.Texts())
	}
	if !player.Snapshot().Paused {
		t.Fatalf("a volume swipe must not resume playback")
	}

	// A short press is a tap that toggles pause; a held press boosts
	// and does not toggle.
	stage := ui.Point{X: 550, Y: 400}
	tt.PressButton(stage, 0, 1)
	waitSnap("no boost before the long-press delay", func(s mpvplayer.Snapshot) bool { return s.Speed == 1 })
	tt.Advance(longPressSpeed + 100*time.Millisecond)
	waitSnap("long press boosts", func(s mpvplayer.Snapshot) bool { return s.Speed == 2 })
	tt.ReleaseButton(stage, 0)
	waitSnap("release restores the rate", func(s mpvplayer.Snapshot) bool { return s.Speed == 1 })
	if !player.Snapshot().Paused {
		t.Fatalf("a long press must not toggle playback")
	}
}

func TestEmbeddedMouseWheelAdjustsVolume(t *testing.T) {
	requireEmbeddedPlayer(t)
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=10:size=640x360:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=10",
		"-map", "0:v", "-map", "1:a",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg clip generation failed: %v\n%s", err, out)
	}
	app := silenceEmbeddedAudio(NewApp(&zeroProgressAPI{&fakeAPI{}}, &MemoryTokenStore{}))
	players := &openedPlayers{}
	app.onPlayerOpen = players.add
	app.SetPlaybackResolver(fakeResolver{src: clip})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForTextReal(t, tt, "0:10", 30*time.Second)
	player := players.last()
	if player == nil {
		t.Fatal("no embedded player")
	}
	waitVolume := func(want float64) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if player.Snapshot().Volume == want {
				return
			}
			tt.Frame()
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("volume = %v, want %v", player.Snapshot().Volume, want)
	}
	if err := player.SetVolume(50); err != nil {
		t.Fatal(err)
	}
	waitVolume(50)

	tt.Scroll(ui.Point{X: 550, Y: 400}, 0, -40)
	waitVolume(55)
	tt.Scroll(ui.Point{X: 550, Y: 400}, 0, 40)
	waitVolume(50)
}

// TestFullscreenTapsRevealThenToggle drives the real player in
// fullscreen: one tap only reveals the controls, and a quick second tap
// pauses playback.
func TestFullscreenTapsRevealThenToggle(t *testing.T) {
	requireEmbeddedPlayer(t)
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=10:size=640x360:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=10",
		"-map", "0:v", "-map", "1:a",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg clip generation failed: %v\n%s", err, out)
	}
	app := silenceEmbeddedAudio(NewApp(&zeroProgressAPI{&fakeAPI{}}, &MemoryTokenStore{}))
	app.screen = screenOps{phone: true, bars: func(bool) {}, orient: func(bool) {}}
	players := &openedPlayers{}
	app.onPlayerOpen = players.add
	app.SetPlaybackResolver(fakeResolver{src: clip})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForTextReal(t, tt, "0:10", 30*time.Second)
	player := players.last()
	if player == nil {
		t.Fatal("no embedded player")
	}
	if err := player.Play(); err != nil {
		t.Fatalf("play: %v", err)
	}
	waitSnap := func(what string, cond func(mpvplayer.Snapshot) bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if cond(player.Snapshot()) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		s := player.Snapshot()
		t.Fatalf("%s: paused=%v position=%v", what, s.Paused, s.Position)
	}
	waitSnap("playing", func(s mpvplayer.Snapshot) bool { return !s.Paused })

	app.enterPlayerFullscreen()
	tt.Frame()
	tt.UsePointer(ui.PointerTouch, 0.5)
	stage := ui.Point{X: 550, Y: 400}

	// One tap leaves playback alone.
	tt.ClickAt(stage)
	tt.Advance(50 * time.Millisecond)
	if player.Snapshot().Paused {
		t.Fatal("a single fullscreen tap must only reveal the controls")
	}

	// A second tap shortly after the first toggles playback.
	tt.Advance(100 * time.Millisecond)
	tt.ClickAt(stage)
	waitSnap("double tap pauses", func(s mpvplayer.Snapshot) bool { return s.Paused })
}
