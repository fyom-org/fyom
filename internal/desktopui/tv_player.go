package desktopui

import (
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// MediaSession is the system's media session, which brings the media keys
// of a television's remote to the player.
type MediaSession interface {
	Start(title string, command func(name string))
	Update(playing bool, position time.Duration)
	Stop()
}

const (
	// tvHideChromeTicks is how long the controls stay without a key: a
	// remote takes longer to aim than a mouse.
	tvHideChromeTicks = 20
	// tvSeekDelay is how long after the last arrow the player seeks: an
	// arrow held runs through the video without loading each stop.
	tvSeekDelay = 400 * time.Millisecond
	// tvSeekSettle is how long the bar keeps showing where it sought to,
	// as the player's position catches up.
	tvSeekSettle = 700 * time.Millisecond
)

// tvSeekStep is how far the nth repeat of a held arrow goes.
func tvSeekStep(repeats int) time.Duration {
	switch {
	case repeats >= 20:
		return 60 * time.Second
	case repeats >= 6:
		return 30 * time.Second
	}
	return 10 * time.Second
}

// tvPlayer is the player as a remote drives it. With the controls away
// the keys act on the video: OK pauses, Left and Right seek, Up and Down
// bring the controls. With them shown the arrows move among them.
type tvPlayer struct {
	a        *App
	p        *mpvplayer.Player
	ctx      *ui.Context
	snap     *ui.Signal[*mpvplayer.Snapshot]
	chrome   *ui.Signal[bool]
	idle     *int
	toggle   func()
	settings *ui.Signal[bool]
	// next plays the next episode; nil for what has none.
	next func()

	stage, play, bar ui.Element
	// entry is the control the focus goes to as they show.
	entry ui.Element

	// target is where the arrows got to before the player follows, in
	// seconds; negative while none was pressed.
	target  *ui.Signal[float64]
	repeats int
	cancel  func()
}

func (t *tvPlayer) show(entry ui.Element) {
	*t.idle = 0
	if t.chrome.Peek() {
		entry.Focus()
		return
	}
	t.entry = entry
	t.chrome.Set(true)
}

// key takes the remote's keys while the controls are away.
func (t *tvPlayer) key(k ui.KeyEvent) bool {
	*t.idle = 0
	if k.Mods != 0 || t.chrome.Peek() {
		return false
	}
	switch k.Key {
	case ui.KeyEnter:
		if !k.Repeat {
			t.show(t.play)
			t.toggle()
		}
	case ui.KeyLeft, ui.KeyRight:
		t.show(t.bar)
		t.arrow(k)
	case ui.KeyUp, ui.KeyDown:
		t.show(t.play)
	default:
		return false
	}
	return true
}

// arrow seeks for Left and Right, on the bar or the bare video.
func (t *tvPlayer) arrow(k ui.KeyEvent) {
	if k.Repeat {
		t.repeats++
	} else {
		t.repeats = 0
	}
	step := tvSeekStep(t.repeats)
	if k.Key == ui.KeyLeft {
		step = -step
	}
	t.seekBy(step)
}

func (t *tvPlayer) seekBy(step time.Duration) {
	snap := t.p.Snapshot()
	if snap.Duration <= 0 {
		return
	}
	*t.idle = 0
	from := snap.Position.Seconds()
	if at := t.target.Peek(); at >= 0 {
		from = at
	}
	last := max(snap.Duration.Seconds()-1, 0)
	t.target.Set(min(max(from+step.Seconds(), 0), last))
	t.stopTimer()
	t.cancel = t.ctx.After(tvSeekDelay, func() {
		_ = t.p.Seek(time.Duration(t.target.Peek() * float64(time.Second)))
		t.cancel = t.ctx.After(tvSeekSettle, func() {
			t.cancel = nil
			t.target.Set(-1)
		})
	})
}

func (t *tvPlayer) stopTimer() {
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
}

// command runs a media key of the remote.
func (t *tvPlayer) command(name string, closeAll func()) {
	switch name {
	case "play":
		_ = t.p.Play()
	case "pause":
		_ = t.p.Pause()
	case "stop":
		closeAll()
		return
	case "next":
		if t.next != nil {
			t.next()
		}
		return
	case "forward":
		t.seekBy(tvSeekStep(6))
	case "rewind":
		t.seekBy(-tvSeekStep(6))
	}
	t.show(t.play)
}

// seconds is where the bar stands: where the arrows got to, else where
// the video is.
func (t *tvPlayer) seconds() float64 {
	if at := t.target.Get(); at >= 0 {
		return at
	}
	return t.shown().Position.Seconds()
}

func (t *tvPlayer) shown() mpvplayer.Snapshot {
	if sp := t.snap.Get(); sp != nil {
		return *sp
	}
	return mpvplayer.Snapshot{}
}

// watch keeps the focus with what the keys act on, and the media session
// with the video.
func (t *tvPlayer) watch(title string, closeAll func()) {
	ui.OnCleanup(t.stopTimer)
	ui.Watch(t.chrome.Get, func(on, _ bool) {
		to := t.stage
		if on {
			if to = t.play; t.entry.Valid() {
				to = t.entry
			}
			t.entry = ui.Element{}
		}
		// Posted: the controls take the focus once they take input.
		t.ctx.Post(func() { to.Focus() })
	})
	// The controls stay while the settings over them are open.
	ui.Watch(t.snap.Get, func(_, _ *mpvplayer.Snapshot) {
		if t.settings.Peek() {
			*t.idle = 0
		}
	})
	session := t.a.mediaSession
	if session == nil {
		return
	}
	session.Start(title, func(name string) { t.ctx.Post(func() { t.command(name, closeAll) }) })
	type mark struct {
		playing bool
		at      int64
	}
	// The system counts on from the position itself; a mark each ten
	// seconds corrects it after a seek.
	ui.Watch(func() mark {
		snap := t.shown()
		return mark{!snap.Paused && !snap.EOF, int64(snap.Position / (10 * time.Second))}
	}, func(m, _ mark) {
		session.Update(m.playing, t.p.Snapshot().Position)
	})
	ui.OnCleanup(session.Stop)
}

// tvSelections are the player's choices the settings panel edits.
type tvSelections struct {
	tracks                           *ui.Signal[string]
	sub, aud, chapter, speed, aspect *ui.Signal[string]
	subManual, audManual, chapManual *bool
	speedManual                      *bool
	subtitles                        []client.SubtitleFile
}

// controls lays the television's controls over the video: the title and
// the bar at the bottom, with few large buttons and the rest in a panel.
func (t *tvPlayer) controls(title, meta string, sel tvSelections) {
	white := s.TextColor(s.RGB(255, 255, 255))
	soft := s.Of(s.FontSize(14), s.TextColor(s.RGBA(255, 255, 255, 0.8)))
	fade := s.Of(s.Opacity(func() float32 {
		if t.chrome.Get() {
			return 1
		}
		return 0
	}), ui.Animate(&ui.Transition{Opacity: true}))

	ui.Show(func() bool {
		snap := t.shown()
		return snap.Buffering || snap.State == mpvplayer.StateLoading
	}, func() {
		ui.Column().Style(s.Position(s.Absolute), s.Size(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).
			PassThrough(true).Children(func() {
			ui.Spinner().Style(s.Width(48), s.Height(48), white)
			ui.Text(t.a.T("player.buffering")).Style(white)
		})
	})

	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(260),
		ui.GradientFill(playerBottomScrim), fade).PassThrough(true).IgnoreInput(true)
	ui.Column().Style(
		s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
		s.Padding(0, 48, 28), s.Gap(12), fade,
	).IgnoreInput(func() bool { return !t.chrome.Get() }).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(24), s.FontWeight(s.Bold), white, s.MaxLines(1))
			if meta != "" {
				ui.Text(meta).Style(soft, s.MaxLines(1))
			}
		})
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return clock(int(t.seconds())) }).Style(soft, s.MinWidth(56))
			t.seekBar()
			ui.Text(func() string { return clock(int(t.shown().Duration.Seconds())) }).Style(soft)
		})
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			t.play = tvPlayerButton("Play/Pause", func() string {
				if snap := t.shown(); snap.Paused || snap.EOF {
					return t.a.T("player.play")
				}
				return t.a.T("player.pause")
			}, func() *ui.SVG {
				snap := t.shown()
				switch {
				case snap.EOF:
					return iconReplay
				case snap.Paused:
					return iconPlay
				}
				return iconPause
			}, t.toggle).AutoFocus()
			if t.next != nil {
				tvPlayerButton("Next episode", func() string { return t.a.T("player.nextEpisode") },
					func() *ui.SVG { return iconNext }, t.next)
			}
			tvPlayerButton("Playback settings", func() string { return t.a.T("player.settings") },
				func() *ui.SVG { return iconMore }, func() { t.settings.Set(true) })
		})
	})

	ui.DialogBase(t.settings, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Justify(s.End), s.Background(s.RGBA(0, 0, 0, 0.35)))
		panel.Label(t.a.T("player.settings")).Style(
			s.Width(400), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(tvEdgeY, tvEdgeX))
		ui.ScrollView().Style(s.Grow(1), s.Gap(14), s.Padding(6)).Children(func() {
			ui.Text(t.a.T("player.settings")).Style(s.FontSize(22), s.FontWeight(s.Bold))
			ui.Dynamic(func() {
				t.a.playerTrackSelects(t.p, t.snap, sel.tracks, sel.sub, sel.aud, sel.chapter,
					sel.subManual, sel.audManual, sel.chapManual, sel.subtitles, func() {})
			})
			t.a.playerSpeedSelect(t.p, sel.speed, sel.speedManual, func() {})
			t.a.playerAspectSelect(t.p, sel.aspect, func() {})
		})
	})
}

func (t *tvPlayer) seekBar() {
	white := s.RGB(255, 255, 255)
	part := func() float32 {
		dur := t.shown().Duration.Seconds()
		if dur <= 0 {
			return 0
		}
		return float32(min(t.seconds()/dur, 1) * 100)
	}
	t.bar = ui.Box().Focusable().Role(ui.RoleSlider).Label("Position").
		Range(0, 100, func() float64 { return float64(part()) }).
		Value(func() string { return clock(int(t.seconds())) }).
		Style(s.Grow(1), s.Height(20), s.Radius(10), s.Padding(0, 6), s.Justify(s.Center)).
		OnKey(func(k ui.KeyEvent) bool {
			if k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeyLeft, ui.KeyRight:
				t.arrow(k)
			case ui.KeyEnter:
				if !k.Repeat {
					t.toggle()
				}
			default:
				return false
			}
			return true
		}).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(s.RGBA(255, 255, 255, 0.3))).Children(func() {
			ui.Box().Style(s.Height(6), s.Radius(3), s.Background(func() s.Color {
				if t.bar.Focused() {
					return white
				}
				return s.Palette.Accent
			}), s.Width(func() s.Length { return s.Percent(part()) }))
		})
	})
}

// tvPlayerButton is a button with its name beside the icon: a remote has
// no pointer to rest on it for a hint.
func tvPlayerButton(label string, text func() string, icon func() *ui.SVG, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(44), s.Padding(0, 18), s.Radius(22),
		s.Background(s.RGBA(255, 255, 255, 0.16)), s.TextColor(s.RGB(255, 255, 255)),
		s.FocusVisible(s.Background(s.RGB(255, 255, 255)), s.TextColor(s.RGB(14, 15, 20))),
	).Children(func() {
		ui.Icon(icon).Style(s.FontSize(20))
		ui.Text(text).Style(s.FontSize(15), s.FontWeight(s.Semibold))
	}).OnClick(onClick)
}
