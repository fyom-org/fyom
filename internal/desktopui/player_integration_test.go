package desktopui

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// waitForTextReal waits on wall-clock time, not frame count: real
// libmpv loading settles asynchronously, and how much real time 200
// tester frames cover varies with window size and machine load (the
// immersive full-window player renders a larger surface than the
// sidebar-squeezed one did). The frame-based waits elsewhere cover
// UI-state transitions, which are frame-driven.
func waitForTextReal(t *testing.T, tt *ui.Tester, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if tt.HasText(want) {
			return
		}
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out after %v waiting for text %q; texts=%q", timeout, want, tt.Texts())
}

// zeroProgressAPI reports no saved progress, so playback starts at 0
// and a test can watch seeks in the position.
type zeroProgressAPI struct{ *fakeAPI }

func (zeroProgressAPI) GetProgress(context.Context, string) (*client.Progress, error) {
	return &client.Progress{}, nil
}

func (zeroProgressAPI) GetProgress2(context.Context, string) (*client.Progress, error) {
	return &client.Progress{}, nil
}

// TestEmbeddedArrowHoldBoostsNotSeeks checks the arrow keys against a
// real position: a tap steps 5s, a hold boosts instead, and the key's
// auto-repeat under the boost steps nothing.
func TestEmbeddedArrowHoldBoostsNotSeeks(t *testing.T) {
	requireEmbeddedPlayer(t)
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=20:size=320x240:rate=10",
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
		t.Fatalf("%s: speed %v, position %v", what, s.Speed, s.Position)
	}
	at := func(sec float64) func(mpvplayer.Snapshot) bool {
		return func(s mpvplayer.Snapshot) bool { return s.Position.Seconds() >= sec }
	}

	// A tap steps 5s: the clip opens at 0.
	tt.KeyPress(0, ui.KeyRight)
	tt.KeyRelease(0, ui.KeyRight)
	waitSnap("tap steps forward 5s", at(5))
	time.Sleep(200 * time.Millisecond)
	afterTap := player.Snapshot().Position
	if d := afterTap - 5*time.Second; d > time.Second || d < -time.Second {
		t.Fatalf("a tap stepped to %v, not about 5s", afterTap)
	}

	// A desktop whose repeat delay is shorter than the long-press
	// delay auto-repeats during it. Neither the press nor its repeats
	// step, or a hold jumps ahead before it boosts.
	tt.KeyPress(0, ui.KeyRight)
	time.Sleep(200 * time.Millisecond)
	afterPress := player.Snapshot().Position
	if d := afterPress - afterTap; d > 1500*time.Millisecond || d < -500*time.Millisecond {
		t.Fatalf("the press stepped the position: %v -> %v", afterTap, afterPress)
	}
	for range 6 {
		tt.KeyRepeat(0, ui.KeyRight)
		tt.Advance(30 * time.Millisecond)
	}
	// Repeats within the delay: no step, and the speed is unchanged.
	time.Sleep(200 * time.Millisecond)
	if got := player.Snapshot().Position; got > afterPress+1500*time.Millisecond || got < afterPress-500*time.Millisecond {
		t.Fatalf("auto-repeat within the long-press delay stepped the position: %v -> %v", afterPress, got)
	}
	waitSnap("repeats in the delay leave the speed alone", func(s mpvplayer.Snapshot) bool { return s.Speed == 1 })
	// Let go of it within the delay: that is a tap, which steps once.
	tt.KeyRelease(0, ui.KeyRight)
	waitSnap("a press with repeats, released within the delay, steps 5s", at(afterPress.Seconds()+4))

	// A hold past the delay boosts; its auto-repeat steps nothing
	// under the boost either.
	tt.KeyPress(0, ui.KeyLeft)
	tt.Advance(longPressSpeed + 100*time.Millisecond)
	waitSnap("held arrow boosts", func(s mpvplayer.Snapshot) bool { return s.Speed == 2 })
	under := player.Snapshot().Position
	for range 5 {
		tt.KeyRepeat(0, ui.KeyLeft)
		tt.Advance(30 * time.Millisecond)
	}
	// At 2x, 150ms of tester time passes in real time too; only a step
	// of 5s shows a jump that large.
	if got := player.Snapshot().Position; got > under+3*time.Second || got < under-3*time.Second {
		t.Fatalf("auto-repeat under the boost stepped the position: %v -> %v", under, got)
	}
	tt.KeyRelease(0, ui.KeyLeft)
	waitSnap("release restores 1x", func(s mpvplayer.Snapshot) bool { return s.Speed == 1 })

	// The hold's release is not a tap: it steps nothing.
	if got := player.Snapshot().Position; got > under+3*time.Second || got < under-3*time.Second {
		t.Fatalf("the release of a hold stepped the position: %v -> %v", under, got)
	}

	// A tap still steps once after a hold.
	presses := player.Snapshot().Position
	tt.KeyPress(0, ui.KeyLeft)
	tt.KeyRelease(0, ui.KeyLeft)
	waitSnap("a press after a hold still steps back 5s", func(s mpvplayer.Snapshot) bool {
		return s.Position < presses-4*time.Second
	})
}

func TestPlayerAsyncOpenErrorShowsFallback(t *testing.T) {
	requireEmbeddedPlayer(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	app := silenceEmbeddedAudio(newTestApp())
	app.SetPlaybackResolver(fakeResolver{src: srv.URL + "/missing.mkv"})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForTextReal(t, tt, "loading failed", 10*time.Second)
}

// requireEmbeddedPlayer skips the test when ffmpeg or libmpv is
// unavailable, as the real player tests need both.
func requireEmbeddedPlayer(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skipf("ffmpeg unavailable: %v", err)
	}
	probeOK := atomic.Bool{}
	var probeErr error
	done := atomic.Bool{}
	go func() {
		defer done.Store(true)
		p, err := mpvplayer.New(mpvplayer.Options{AudioOutput: "null"})
		if err != nil {
			probeErr = err
			return
		}
		_ = p.Close()
		probeOK.Store(true)
	}()
	for i := 0; i != 200 && !done.Load(); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if !probeOK.Load() {
		t.Skipf("libmpv unavailable: %v", probeErr)
	}
}

// openedPlayers records each embedded player the app opens, so a test
// can read the live mpv state behind the UI.
type openedPlayers struct {
	mu      sync.Mutex
	players []*mpvplayer.Player
}

func (o *openedPlayers) add(p *mpvplayer.Player) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.players = append(o.players, p)
}

// last returns the player opened most recently.
func (o *openedPlayers) last() *mpvplayer.Player {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.players) == 0 {
		return nil
	}
	return o.players[len(o.players)-1]
}

// TestLongPressRateMatchesWebBoost pins the desktop long-press rate to
// the web player's longPressRate: double the current rate, at least
// 2x, at most 4x.
func TestLongPressRateMatchesWebBoost(t *testing.T) {
	for _, tc := range []struct {
		current, want float64
	}{
		{1, 2},
		{0.5, 2}, // floored at 2x
		{1.25, 2.5},
		{1.5, 3},
		{2, 4},
		{3, 4},          // capped at 4x
		{4, 4},          // already at the cap
		{0, 2},          // invalid rates fall back to 2x
		{-1, 2},         //
		{math.NaN(), 2}, //
	} {
		if got := longPressRate(tc.current); got != tc.want {
			t.Errorf("longPressRate(%v) = %v, want %v", tc.current, got, tc.want)
		}
	}
}

// TestEmbeddedPlayerPlaysLocalFile exercises the real libmpv-backed
// player through the desktop UI. It skips when ffmpeg or libmpv is
// unavailable in the environment (runtime discovery: MYGO_NATIVE_MPV,
// mygo plugin dir, or system libmpv).
func TestEmbeddedPlayerPlaysLocalFile(t *testing.T) {
	requireEmbeddedPlayer(t)

	dir := t.TempDir()
	subs := filepath.Join(dir, "subs.srt")
	if err := os.WriteFile(subs, []byte("1\n00:00:00,000 --> 00:00:02,000\nHello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta := filepath.Join(dir, "meta.txt")
	metaText := ";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=2000\ntitle=Intro\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=2000\nEND=3000\ntitle=Main\n"
	if err := os.WriteFile(meta, []byte(metaText), 0o644); err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join(dir, "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=3:size=320x240:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-i", subs,
		"-f", "ffmetadata", "-i", meta,
		"-map", "0:v", "-map", "1:a", "-map", "2:0",
		"-map_metadata", "3",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-c:s", "srt",
		clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg clip generation failed: %v\n%s", err, out)
	}

	app := newTestApp()
	players := &openedPlayers{}
	app.onPlayerOpen = players.add
	app.SetPlaybackResolver(fakeResolver{src: clip})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForTextReal(t, tt, "0:03", 30*time.Second)
	waitForText(t, tt, "aac")
	waitForText(t, tt, "Open external player")
	for i := 0; i != 20; i++ {
		tt.Frame()
	}
	if tt.HasText("Audio off") {
		t.Fatalf("audio must default to a selected track, not off; texts=%q", tt.Texts())
	}

	countExact := func(want string) int {
		n := 0
		for _, tx := range tt.Texts() {
			if tx == want {
				n++
			}
		}
		return n
	}
	// The fake progress (30s) lands this 3s clip at EOF, so Space may
	// restart playback instead of pausing; assert the toggle flips
	// the play/pause affordance either way.
	notPlaying := func() bool { return countExact("Play") != 0 || countExact("Replay") != 0 }
	wasNotPlaying := notPlaying()
	tt.Key(0, ui.KeySpace)
	waitFor(t, tt, "Space toggles playback", func() bool { return notPlaying() != wasNotPlaying })
	wasNotPlaying = notPlaying()
	time.Sleep(400 * time.Millisecond)
	tt.Key(0, ui.KeySpace)
	waitFor(t, tt, "Space toggles back", func() bool { return notPlaying() != wasNotPlaying })

	if err := tt.Click("Chapter"); err != nil {
		t.Fatalf("open chapter list: %v texts=%q", err, tt.Texts())
	}
	if err := tt.Click("Main"); err != nil {
		t.Fatalf("pick chapter Main: %v texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Main")

	if err := tt.Click("Speed"); err != nil {
		t.Fatalf("open speed list: %v texts=%q", err, tt.Texts())
	}
	if err := tt.Click("1.50x"); err != nil {
		t.Fatalf("pick speed 1.50x: %v texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "1.50x")
	// 4x is offered and applies: the speed must reach mpv, not just the
	// selector's label.
	if err := tt.Click("Speed"); err != nil {
		t.Fatalf("reopen speed list: %v texts=%q", err, tt.Texts())
	}
	if err := tt.Click("4.00x"); err != nil {
		t.Fatalf("pick speed 4.00x: %v texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "4.00x")
	player := players.last()
	if player == nil {
		t.Fatalf("no embedded player after picking a speed")
	}
	waitForSnap := func(what string, want float64) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if got := player.Snapshot().Speed; got == want {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s: speed is %v, want %v", what, player.Snapshot().Speed, want)
	}
	waitForSnap("speed 4.00x applied", 4)

	// Reset to 1x for the long-press check below.
	if err := tt.Click("Speed"); err != nil {
		t.Fatalf("reopen speed list: %v texts=%q", err, tt.Texts())
	}
	if err := tt.Click("1.00x"); err != nil {
		t.Fatalf("pick speed 1.00x: %v texts=%q", err, tt.Texts())
	}
	waitForSnap("speed 1.00x applied", 1)

	// Holding the mouse on the stage boosts playback at 2x while held
	// (double the 1x rate), restores it on release, and does not toggle
	// play/pause: a long press is not a click.
	stage := ui.Point{X: 550, Y: 400}
	tt.PressButton(stage, 0, 1)
	waitForSnap("no boost before the long-press delay", 1)
	tt.Advance(longPressSpeed + 100*time.Millisecond)
	waitFor(t, tt, "boost pill while held", func() bool { return tt.HasText("2x") })
	waitForSnap("long-press boost applied", 2)
	tt.ReleaseButton(stage, 0)
	waitForSnap("rate restored after release", 1)
	waitFor(t, tt, "boost pill gone after release", func() bool { return !tt.HasText("2x") })
	// Toggle counts: a swallowed click leaves the play/pause affordance
	// where it was.
	before := countExact("Play") != 0 || countExact("Replay") != 0
	tt.Frame()
	if after := countExact("Play") != 0 || countExact("Replay") != 0; after != before {
		t.Fatalf("long press must not toggle playback: not-playing was %v, now %v", before, after)
	}
	// A long press on a 3x selection stays within the 4x cap and
	// restores 3x, the chosen rate, on release.
	if err := tt.Click("Speed"); err != nil {
		t.Fatalf("reopen speed list: %v texts=%q", err, tt.Texts())
	}
	if err := tt.Click("3.00x"); err != nil {
		t.Fatalf("pick speed 3.00x: %v texts=%q", err, tt.Texts())
	}
	waitForSnap("speed 3.00x applied", 3)
	tt.PressButton(stage, 0, 1)
	tt.Advance(longPressSpeed + 100*time.Millisecond)
	waitForSnap("long-press at 3x boosts to the 4x cap", 4)
	tt.ReleaseButton(stage, 0)
	waitForSnap("3x restored after release", 3)
	// An arrow key held boosts like a held press: the first press
	// steps 5s, a hold past the delay speeds up, the release restores.
	// The clip is 3s and already at EOF, so position cannot show the
	// step; the rate and the pill show the hold.
	tt.KeyPress(0, ui.KeyRight)
	waitForSnap("no boost on the arrow's first press", 3)
	tt.Advance(longPressSpeed + 100*time.Millisecond)
	waitFor(t, tt, "boost pill while the arrow is held", func() bool { return tt.HasText("4x") })
	waitForSnap("held arrow boosts 3x to the 4x cap", 4)
	// Auto-repeat under the boost must not step.
	tt.KeyRepeat(0, ui.KeyRight)
	waitForSnap("auto-repeat keeps the boost", 4)
	tt.KeyRelease(0, ui.KeyRight)
	waitForSnap("rate restored when the arrow is released", 3)
	waitFor(t, tt, "boost pill gone once the arrow is released", func() bool { return !tt.HasText("4x") })

	// Losing the keyboard (the window blurs) ends a held arrow's boost.
	tt.KeyPress(0, ui.KeyLeft)
	tt.Advance(longPressSpeed + 100*time.Millisecond)
	waitForSnap("held left arrow boosts", 4)
	tt.SetFocused(false)
	waitForSnap("blur restores the rate", 3)
	tt.SetFocused(true)
	tt.KeyRelease(0, ui.KeyLeft)

	// A tap shorter than the delay never boosts.
	tt.KeyPress(0, ui.KeyRight)
	tt.Advance(longPressSpeed - 100*time.Millisecond)
	tt.KeyRelease(0, ui.KeyRight)
	tt.Advance(longPressSpeed)
	waitForSnap("an arrow tap leaves the rate alone", 3)
	if tt.HasText("4x") {
		t.Fatalf("an arrow tap must not show the boost pill; texts=%q", tt.Texts())
	}
	// Regression: opening the audio-track popup must survive snapshot
	// ticks (controls must not be rebuilt under the open popup).
	if err := tt.Click("Audio track"); err != nil {
		t.Fatalf("open audio track popup: %v texts=%q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	count := 0
	for _, tx := range tt.Texts() {
		if strings.Contains(tx, "aac") {
			count++
		}
	}
	if count == 0 {
		t.Fatalf("audio track popup closed during snapshot ticks (label count=%d); texts=%q", count, tt.Texts())
	}

	// Auto-next: the fake progress (30s) lands the episode at EOF on
	// load, which must auto-advance to the following episode.
	app.router.Push("/play/ep1")
	waitFor(t, tt, "autoplay next episode", func() bool { return app.router.Path() == "/play/ep2" })
}

// TestEmbeddedSubtitleUserPrefFallback verifies that with no external
// sidecars, the user's PreferredSubtitleLangs selects the matching
// embedded subtitle track over the muxer-default first track.
func TestEmbeddedSubtitleUserPrefFallback(t *testing.T) {
	requireEmbeddedPlayer(t)

	dir := t.TempDir()
	enSubs := filepath.Join(dir, "en.srt")
	zhSubs := filepath.Join(dir, "zh.srt")
	if err := os.WriteFile(enSubs, []byte("1\n00:00:00,000 --> 00:00:02,000\nHello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zhSubs, []byte("1\n00:00:00,000 --> 00:00:02,000\n你好\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join(dir, "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=3:size=320x240:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-i", enSubs,
		"-i", zhSubs,
		"-map", "0:v", "-map", "1:a", "-map", "2:0", "-map", "3:0",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-c:s", "srt",
		"-metadata:s:0", "language=eng",
		"-metadata:s:1", "language=zho",
		clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg clip generation failed: %v\n%s", err, out)
	}

	app := newTestApp()
	app.SetPlaybackResolver(fakeResolver{src: clip})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.user.Set(&client.User{ID: "u1", Username: "alice", Role: "user", PreferredSubtitleLangs: "zh"})
	app.router.Push("/play/m1")
	waitForTextReal(t, tt, "0:03", 30*time.Second)
	// The collapsed selector shows the selected track label: the zh
	// embedded track must be selected over the muxer-default en track.
	waitFor(t, tt, "zh embedded subtitle selected", func() bool {
		for _, tx := range tt.Texts() {
			if strings.Contains(tx, "Chinese") {
				return true
			}
		}
		return false
	})
	if err := tt.Click("Subtitle track"); err != nil {
		t.Fatalf("open subtitle track popup: %v texts=%q", err, tt.Texts())
	}
	waitFor(t, tt, "zh embedded subtitle listed", func() bool {
		for _, tx := range tt.Texts() {
			if strings.Contains(tx, "Chinese") {
				return true
			}
		}
		return false
	})
}

// TestPlayerForwardReopensAfterFinishedPlayback covers leaving a finished
// title and returning with Forward. The player page closes libmpv on the
// way out, so Forward has to open the item again instead of restoring
// the closed page.
func TestPlayerForwardReopensAfterFinishedPlayback(t *testing.T) {
	requireEmbeddedPlayer(t)

	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=2:size=320x240:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-map", "0:v", "-map", "1:a",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg clip generation failed: %v\n%s", err, out)
	}

	app := newTestApp()
	players := &openedPlayers{}
	app.onPlayerOpen = players.add
	app.SetPlaybackResolver(fakeResolver{src: clip})
	tt := ui.NewTester(app.View, 1100, 800)
	t.Cleanup(tt.Close)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/m1")
	waitForText(t, tt, "Play")
	settle(tt, 90) // let the detail page finish sliding in before clicking Play
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play: %v texts=%q", err, tt.Texts())
	}
	waitForTextReal(t, tt, "0:02", 30*time.Second)
	waitFor(t, tt, "playback ended", func() bool {
		p := players.last()
		return p != nil && p.Snapshot().EOF
	})

	if err := tt.Click("Back"); err != nil {
		t.Fatalf("click Back: %v texts=%q", err, tt.Texts())
	}
	waitFor(t, tt, "returned from player", func() bool { return app.router.Path() == "/media/m1" })
	if err := tt.Click("Forward"); err != nil {
		t.Fatalf("click Forward: %v texts=%q", err, tt.Texts())
	}
	waitFor(t, tt, "forward to player", func() bool { return app.router.Path() == "/play/m1" })
	waitForTextReal(t, tt, "0:02", 30*time.Second)
	if tt.HasText("The built-in player is unavailable for this item. Open it in your external player instead.") {
		t.Fatalf("Forward showed the unavailable fallback; texts=%q", tt.Texts())
	}
	if players.last() == nil {
		t.Fatal("Forward did not open the embedded player again")
	}
}
