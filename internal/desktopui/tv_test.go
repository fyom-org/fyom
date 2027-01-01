package desktopui

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/discovery"
)

// tvAPI serves a library of several pages.
type tvAPI struct {
	*fakeAPI
	total int

	mu    sync.Mutex
	pages []int
}

func (f *tvAPI) ListMedia(_ context.Context, p client.ListParams) (*client.MediaList, error) {
	f.mu.Lock()
	f.pages = append(f.pages, p.Page)
	f.mu.Unlock()
	list := &client.MediaList{Total: f.total, Page: p.Page, PageSize: p.PageSize}
	for i := (p.Page - 1) * p.PageSize; i < min(p.Page*p.PageSize, f.total); i++ {
		list.Items = append(list.Items, client.MediaItem{
			ID: fmt.Sprintf("i%03d", i), Type: "movie", Title: fmt.Sprintf("Movie %03d", i), Year: new(2024),
		})
	}
	return list, nil
}

func (f *tvAPI) lastPage() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	last := 0
	for _, p := range f.pages {
		last = max(last, p)
	}
	return last
}

func newTVTest(t *testing.T, api API) (*App, *ui.Tester) {
	t.Helper()
	app := silenceEmbeddedAudio(NewApp(api, &MemoryTokenStore{}))
	app.tv = true
	app.screen.phone = true
	tt := ui.NewTester(app.View, 960, 540)
	t.Cleanup(tt.Close)
	loginAs(t, tt, "alice", "secret")
	settle(tt, 60)
	return app, tt
}

func wantFocus(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	settle(tt, 30)
	if !tt.Focused(label) {
		t.Fatalf("%q does not have the focus; texts=%q", label, tt.Texts())
	}
}

// focusedCard is the library card with the focus, "" for none.
func focusedCard(tt *ui.Tester, total int) string {
	for i := range total {
		if label := fmt.Sprintf("Movie %03d", i); tt.Focused(label) {
			return label
		}
	}
	return ""
}

func press(tt *ui.Tester, keys ...ui.Key) {
	for _, k := range keys {
		tt.Key(0, k)
		settle(tt, 30)
	}
}

// A remote reaches every part of the home page, and a detail page gives
// the card it was opened from the focus back.
func TestTVRemoteWalksHomeAndReturns(t *testing.T) {
	app, tt := newTVTest(t, &fakeAPI{})
	wantFocus(t, tt, "Continue Film One")
	press(tt, ui.KeyDown)
	wantFocus(t, tt, "Film One")
	press(tt, ui.KeyRight)
	wantFocus(t, tt, "Series Two")

	press(tt, ui.KeyEnter)
	waitForText(t, tt, "A film about things.")
	settle(tt, 60)
	wantFocus(t, tt, "Play")
	press(tt, ui.KeyBack)
	settle(tt, 60)
	wantFocus(t, tt, "Series Two")

	press(tt, ui.KeyLeft, ui.KeyLeft)
	if tt.Focused("Film One") || tt.Focused("Series Two") {
		t.Fatal("Left from the first card does not reach the rail")
	}
	if app.router.Path() != "/" {
		t.Fatalf("moving the focus navigated to %q", app.router.Path())
	}
}

// Back on a section returns home, and on Home it is left to the system,
// which leaves the app.
func TestTVBackGoesHomeThenToTheSystem(t *testing.T) {
	app, tt := newTVTest(t, &tvAPI{fakeAPI: &fakeAPI{}, total: 12})
	if err := tt.Focus("Library"); err != nil {
		t.Fatal(err)
	}
	press(tt, ui.KeyEnter)
	waitForText(t, tt, "12 items")
	if app.router.CanGoBack() {
		t.Fatal("the rail piles up history")
	}
	press(tt, ui.KeyEscape)
	if got := app.router.Path(); got != "/" {
		t.Fatalf("Back on the library went to %q, want home", got)
	}
	press(tt, ui.KeyEscape)
	if got := app.router.Path(); got != "/" {
		t.Fatalf("Back on home went to %q", got)
	}
}

// Down through the library loads the next page, keeping the focus where
// it is; Left and Up leave the grid rather than wrap inside it.
func TestTVLibraryGridLoadsMoreAndLetsTheFocusOut(t *testing.T) {
	api := &tvAPI{fakeAPI: &fakeAPI{}, total: 150}
	app, tt := newTVTest(t, api)
	app.router.Reset("/library")
	waitForText(t, tt, "150 items")
	settle(tt, 60)
	wantFocus(t, tt, "Movie 000")

	press(tt, ui.KeyDown)
	if got := focusedCard(tt, 150); got == "Movie 000" || got == "" {
		t.Fatalf("Down from the first row: focus on %q", got)
	}
	press(tt, ui.KeyLeft)
	if got := focusedCard(tt, 150); got != "" {
		t.Fatalf("Left from the first column wrapped to %q", got)
	}
	press(tt, ui.KeyRight)

	prev := ""
	for range 40 {
		press(tt, ui.KeyDown)
		time.Sleep(time.Millisecond)
		card := focusedCard(tt, 150)
		if card == "" {
			t.Fatalf("the focus left the grid going down after %q; texts=%q", prev, tt.Texts())
		}
		if card < prev {
			t.Fatalf("the focus jumped back from %q to %q", prev, card)
		}
		prev = card
	}
	if got := api.lastPage(); got != 3 {
		t.Fatalf("loaded up to page %d, want 3", got)
	}
	if prev < "Movie 144" {
		t.Fatalf("Down stopped at %q, before the last row", prev)
	}
}

// The arrows pass over the status without changing it: it is picked from
// a list instead.
func TestTVDetailStatusNeedsOK(t *testing.T) {
	api := &statusAPI{fakeAPI: &fakeAPI{}}
	app, tt := newTVTest(t, api)
	app.openMedia("m1")
	waitForText(t, tt, "A film about things.")
	settle(tt, 60)
	press(tt, ui.KeyDown)
	wantFocus(t, tt, "Status")
	press(tt, ui.KeyRight, ui.KeyLeft, ui.KeyDown)
	if got := api.saved(); got != "" {
		t.Fatalf("the arrows alone set the status to %q", got)
	}
	if tt.HasText("Dropped") {
		t.Fatal("an arrow opened the status list")
	}
	press(tt, ui.KeyEnter)
	waitForText(t, tt, "Dropped")
	press(tt, ui.KeyDown, ui.KeyEnter)
	waitFor(t, tt, "the status to save", func() bool { return api.saved() == "watched" })
}

type statusAPI struct {
	*fakeAPI
	mu     sync.Mutex
	status string
}

func (f *statusAPI) SetStatus(_ context.Context, _, status string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = status
	return nil
}

func (f *statusAPI) saved() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

// A television without a server looks for one by itself, once.
func TestTVFirstRunScansForServers(t *testing.T) {
	var mu sync.Mutex
	scans := 0
	lan := NewLAN(LANOptions{
		TV: true,
		Browse: func(_ context.Context, found func([]discovery.Candidate)) error {
			mu.Lock()
			scans++
			mu.Unlock()
			found([]discovery.Candidate{{ID: "a", Name: "Living room", Addresses: []string{"http://192.168.1.9:27402"}}})
			return nil
		},
	})
	tt := ui.NewTester(lan.View, 960, 540)
	t.Cleanup(tt.Close)
	waitForText(t, tt, "Living room")
	settle(tt, 60)
	mu.Lock()
	defer mu.Unlock()
	if scans != 1 {
		t.Fatalf("scanned %d times, want once", scans)
	}
}

// fakeMediaSession records what the player tells the system.
type fakeMediaSession struct {
	command func(string)
	title   string
	playing bool
	stopped bool
}

func (f *fakeMediaSession) Start(title string, command func(string)) {
	f.title, f.command, f.stopped = title, command, false
}
func (f *fakeMediaSession) Update(playing bool, _ time.Duration) { f.playing = playing }
func (f *fakeMediaSession) Stop()                                { f.stopped = true }

// TestTVPlayerRemote drives a real player with a remote's keys alone.
func TestTVPlayerRemote(t *testing.T) {
	requireEmbeddedPlayer(t)
	clip := filepath.Join(t.TempDir(), "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=120:size=320x180:rate=5",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=120",
		"-map", "0:v", "-map", "1:a", "-g", "5",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg clip generation failed: %v\n%s", err, out)
	}
	app, tt := newTVTest(t, &zeroProgressAPI{&fakeAPI{}})
	session := &fakeMediaSession{}
	app.mediaSession = session
	players := &openedPlayers{}
	app.onPlayerOpen = players.add
	app.SetPlaybackResolver(fakeResolver{src: clip})
	app.openMedia("m1")
	waitForText(t, tt, "A film about things.")
	settle(tt, 60)
	press(tt, ui.KeyEnter)
	waitForTextReal(t, tt, "2:00", 30*time.Second)
	player := players.last()
	until := func(what string, cond func(mpvplayer.Snapshot) bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if cond(player.Snapshot()) {
				return
			}
			tt.Frame()
			time.Sleep(10 * time.Millisecond)
		}
		snap := player.Snapshot()
		t.Fatalf("%s: paused=%v position=%v; texts=%q", what, snap.Paused, snap.Position, tt.Texts())
	}
	until("playing", func(s mpvplayer.Snapshot) bool { return !s.Paused && s.Position > 0 })
	wantFocus(t, tt, "Play/Pause")
	if session.title != "Film One" {
		t.Fatalf("media session title %q", session.title)
	}

	// Back clears the controls and leaves the video playing.
	press(tt, ui.KeyEscape)
	wantFocus(t, tt, "Film One")
	if app.router.Path() != "/play/m1" {
		t.Fatalf("the first Back left the player for %q", app.router.Path())
	}

	// On the bare video, OK pauses and brings the controls.
	time.Sleep(400 * time.Millisecond) // togglePlay drops doubled presses
	press(tt, ui.KeyEnter)
	until("OK pauses", func(s mpvplayer.Snapshot) bool { return s.Paused })
	wantFocus(t, tt, "Play/Pause")

	// The bar seeks by ten seconds an arrow, once they stop.
	press(tt, ui.KeyUp)
	wantFocus(t, tt, "Position")
	at := player.Snapshot().Position
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyLeft)
	if moved := player.Snapshot().Position - at; moved > time.Second {
		t.Fatalf("seeked by %v before the arrows stopped", moved)
	}
	tt.Advance(tvSeekDelay + 50*time.Millisecond)
	until("the arrows seek by 20s", func(s mpvplayer.Snapshot) bool {
		moved := s.Position - at
		return moved > 18*time.Second && moved < 22*time.Second
	})
	tt.Advance(tvSeekSettle + 50*time.Millisecond)

	// Settings open over the video; Back closes them alone.
	press(tt, ui.KeyDown)
	if err := tt.Focus("Playback settings"); err != nil {
		t.Fatal(err)
	}
	press(tt, ui.KeyEnter)
	waitForText(t, tt, "Aspect ratio")
	tt.Advance(8 * time.Second)
	if !tt.HasText("Aspect ratio") {
		t.Fatal("the settings closed by themselves")
	}
	press(tt, ui.KeyEscape)
	wantFocus(t, tt, "Playback settings")

	// The remote's own keys reach the player through the session.
	session.command("play")
	until("the play key resumes", func(s mpvplayer.Snapshot) bool { return !s.Paused })
	waitFor(t, tt, "the session to hear of it", func() bool { return session.playing })

	// Left alone the controls go; an arrow on the bare video seeks.
	until("the controls to hide", func(mpvplayer.Snapshot) bool {
		tt.Advance(250 * time.Millisecond)
		return tt.Focused("Film One")
	})
	at = player.Snapshot().Position
	tt.Key(0, ui.KeyRight)
	wantFocus(t, tt, "Position")
	tt.Advance(tvSeekDelay)
	until("an arrow on the video seeks", func(s mpvplayer.Snapshot) bool { return s.Position-at > 9*time.Second })

	// Stop leaves the player.
	session.command("stop")
	waitFor(t, tt, "Stop to leave the player", func() bool { return app.router.Path() == "/media/m1" })
	settle(tt, 60)
	if !session.stopped {
		t.Fatal("the media session outlives the player")
	}
}

func TestTVSeekStepGrowsWhileHeld(t *testing.T) {
	for _, c := range []struct {
		repeats int
		want    time.Duration
	}{{0, 10 * time.Second}, {5, 10 * time.Second}, {6, 30 * time.Second}, {20, 60 * time.Second}} {
		if got := tvSeekStep(c.repeats); got != c.want {
			t.Errorf("step after %d repeats = %v, want %v", c.repeats, got, c.want)
		}
	}
}
