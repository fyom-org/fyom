package desktopui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

func TestContinueCardMetadata(t *testing.T) {
	app := newTestApp()
	season, episode := 2, 3

	if got := app.continueMeta(client.MediaItem{Type: "episode", Season: &season, Episode: &episode}, 3600); got != "S02 E03 · 1:00:00 left" {
		t.Errorf("episode metadata = %q", got)
	}
	if got := app.continueMeta(client.MediaItem{Type: "episode", Title: "The Second Episode", ShowTitle: "A Show", Season: &season, Episode: &episode}, 3600); got != "S02 E03 · The Second Episode · 1:00:00 left" {
		t.Errorf("episode metadata with show title = %q", got)
	}
	if got := app.continueMeta(client.MediaItem{Type: "movie", Year: new(2024)}, 420); got != "2024 · 7 min left" {
		t.Errorf("movie metadata = %q", got)
	}
	if got := app.continueMeta(client.MediaItem{Type: "episode", Season: &season, Episode: &episode, Position: 3570}, 3600); got != "S02 E03 · <1 min left" {
		t.Errorf("nearly-finished metadata = %q", got)
	}
	if got := app.continueMeta(client.MediaItem{Type: "movie"}, 0); got != "" {
		t.Errorf("unknown-duration metadata = %q", got)
	}
}

func TestContinueWatchingStripLayoutAndDetail(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h float32
	}{
		{"desktop", 1000, 760},
		{"phone", 390, 844},
	} {
		t.Run(tc.name, func(t *testing.T) {
			season, episode := 1, 2
			fake := &fakeAPI{continueItems: []client.MediaItem{
				{ID: "m1", Type: "episode", Title: "The Second Episode", ShowTitle: "A Show", Season: &season, Episode: &episode, BackdropURL: new("/backdrop/m1"), Position: 1800, Duration: new(3600)},
				{ID: "m2", Type: "movie", Title: "A Movie", Year: new(2024), Position: 600, Duration: new(7200)},
			}}
			app := NewApp(fake, &MemoryTokenStore{})
			tt := ui.NewTester(app.View, tc.w, tc.h)
			loginAs(t, tt, "alice", "secret")
			waitForText(t, tt, "A Show")
			waitForText(t, tt, "S01 E02 · The Second Episode · 30 min left")
			waitForText(t, tt, "A Movie")

			card, ok := tt.Find("Continue The Second Episode")
			if !ok {
				t.Fatalf("continue card not found; texts=%q", tt.Texts())
			}
			if heading, ok := tt.Find("A Show"); !ok || heading.Y < card.Y {
				t.Errorf("show title is not the card heading: heading=%+v ok=%v card=%+v", heading, ok, card)
			}
			if card.H < 44 {
				t.Errorf("continue card height = %v, want >= 44", card.H)
			}
			// The strip must stay above Recently added instead of
			// expanding all items down the page.
			recent, ok := tt.Find("Recently added")
			if !ok {
				t.Fatalf("recently added section missing; texts=%q", tt.Texts())
			}
			if recent.Y >= 400 {
				t.Errorf("Recently added starts at y=%v, want a compact strip", recent.Y)
			}
			if err := tt.Click("Continue The Second Episode"); err != nil {
				t.Fatalf("open detail from card: %v; texts=%q", err, tt.Texts())
			}
			waitFor(t, tt, "detail route", func() bool { return app.router.Path() == "/media/m1" })
			waitForText(t, tt, "A film about things.")
			settle(tt, 90)
			if err := tt.Click("Play"); err != nil {
				t.Fatalf("play from detail: %v; texts=%q", err, tt.Texts())
			}
			waitForText(t, tt, "Open external player")
		})
	}
}

func TestContinueWatchingEmptyAndUnknownDuration(t *testing.T) {
	app := NewApp(&fakeAPI{continueItems: []client.MediaItem{}}, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 900, 700)
	loginAs(t, tt, "alice", "secret")
	waitForText(t, tt, "Nothing in progress.")
}
