package desktopui

import (
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMpvAspectProperty(t *testing.T) {
	cases := map[string]string{
		"auto":  "no",
		"":      "no",
		"bogus": "no",
		"16:9":  "16:9",
		"4:3":   "4:3",
		"1:1":   "1:1",
		"21:9":  "21:9",
	}
	for value, want := range cases {
		if got := mpvAspectProperty(value); got != want {
			t.Errorf("mpvAspectProperty(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestEmbeddedAspectRatioApplied(t *testing.T) {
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

	waitAspect := func(what string, want float64) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			raw, err := player.GetPropertyString("video-aspect-override")
			if err == nil {
				if got, err := strconv.ParseFloat(raw, 64); err == nil && math.Abs(got-want) < 0.001 {
					return
				}
			}
			tt.Frame()
			time.Sleep(20 * time.Millisecond)
		}
		raw, _ := player.GetPropertyString("video-aspect-override")
		t.Fatalf("%s: video-aspect-override is %q, want %v", what, raw, want)
	}

	if err := tt.Click("Aspect ratio"); err != nil {
		t.Fatalf("open aspect list: %v texts=%q", err, tt.Texts())
	}
	if err := tt.Click("4:3"); err != nil {
		t.Fatalf("pick 4:3: %v texts=%q", err, tt.Texts())
	}
	waitAspect("4:3 applied", 4.0/3.0)

	if err := tt.Click("Aspect ratio"); err != nil {
		t.Fatalf("reopen aspect list: %v texts=%q", err, tt.Texts())
	}
	if err := tt.Click("Auto"); err != nil {
		t.Fatalf("pick Auto: %v texts=%q", err, tt.Texts())
	}
	waitAspect("Auto restores default", -2)
}
