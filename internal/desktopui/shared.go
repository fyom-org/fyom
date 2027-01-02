package desktopui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// atLeast reports whether n is at least threshold, without relational
// operators (kept for simple guard clauses).
func atLeast(n, threshold int) bool {
	for i := 0; i != threshold; i++ {
		if i == n {
			return false
		}
	}
	return true
}

// clock renders seconds as m:ss or h:mm:ss.
func clock(total int) string {
	if total >= 1 {
		h := total / 3600
		m := (total % 3600) / 60
		sec := total % 60
		if h >= 1 {
			return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
		}
		return fmt.Sprintf("%d:%02d", m, sec)
	}
	return "0:00"
}

// progressPercent returns watched percent 0–100 (0 when unknown).
func progressPercent(pos, dur int) int {
	if dur >= 1 && pos >= 1 {
		return min(pos*100/dur, 100)
	}
	return 0
}

// yearText renders the item year or "".
func yearText(item *client.MediaItem) string {
	if item == nil || item.Year == nil {
		return ""
	}
	return fmt.Sprint(*item.Year)
}

// metaLine joins year, type and duration for compact display.
func (a *App) metaLine(item *client.MediaItem) string {
	return a.metaLineMode(item, true)
}

// cardMetaLine joins year and singular type only, for Library/Home cards
// (no duration on cards; detail and player pages keep it via metaLine).
func (a *App) cardMetaLine(item *client.MediaItem) string {
	parts := []string{}
	if y := yearText(item); y != "" {
		parts = append(parts, y)
	}
	switch item.Type {
	case "movie":
		parts = append(parts, a.T("library.movie"))
	case "show":
		parts = append(parts, a.T("library.show"))
	case "episode":
		parts = append(parts, a.T("library.episode"))
	}
	return strings.Join(parts, " · ")
}

func (a *App) metaLineMode(item *client.MediaItem, includeDuration bool) string {
	parts := []string{}
	if y := yearText(item); y != "" {
		parts = append(parts, y)
	}
	switch item.Type {
	case "movie":
		parts = append(parts, a.T("library.typeMovie"))
	case "show":
		parts = append(parts, a.T("library.typeShow"))
	case "episode":
		parts = append(parts, a.T("detail.episodes"))
	}
	if includeDuration && item.Duration != nil && *item.Duration != 0 {
		// Catalog duration is runtime in minutes (NFO).
		parts = append(parts, clock(*item.Duration*60))
	}
	return strings.Join(parts, " · ")
}

var posterBox = s.Of(s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))

// posterView shows a presigned poster/backdrop, with a muted
// placeholder until the bitmap arrives. maxSide bounds the decode.
func (a *App) posterView(url string, maxSide int, width, height s.Length) {
	a.posterViewFn(url, maxSide, func() s.Length { return width }, func() s.Length { return height })
}

// posterViewFn is posterView with sizes that follow the window, for
// heroes that shrink on phones.
func (a *App) posterViewFn(url string, maxSide int, width, height func() s.Length) {
	sig := a.posterSignal(url, maxSide)
	ui.Box().Style(posterBox, s.Width(width), s.Height(height)).PassThrough(true).Children(func() {
		ui.Dynamic(func() {
			if bmp := sig.Get(); bmp != nil {
				// PassThrough: the image must not swallow presses, or
				// grid cells showing it can never be clicked/activated.
				ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill)).PassThrough(true)
			}
		})
	})
}

// posterFill shows a 2:3 poster as wide as its cell, so grid columns on
// a phone stay the same shape as on the desktop.
func (a *App) posterFill(url string, maxSide int) {
	sig := a.posterSignal(url, maxSide)
	ui.Box().Style(posterBox, s.Width(s.Fill), s.AspectRatio(2.0/3.0)).PassThrough(true).Children(func() {
		ui.Dynamic(func() {
			if bmp := sig.Get(); bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill)).PassThrough(true)
			}
		})
	})
}

// --- Immersive gradient scrims ---
//
// Gradients must be package-level values: the style system compares a
// gradient by identity, so rebuilding one per render breaks state
// comparisons. The hero fade ends at the theme Background (matched
// per appearance) so the banner blends into the page below it with no
// seam; player scrims fade video chrome over the picture.

var heroFadeGradient = ui.LinearGradient{
	Angle: 180, // top -> bottom
	Stops: []ui.GradientStop{
		{Color: s.LightDark(s.RGBA(255, 255, 255, 0), s.RGBA(24, 24, 27, 0)), At: 0},
		{Color: s.LightDark(s.RGBA(255, 255, 255, 0.45), s.RGBA(24, 24, 27, 0.55)), At: 0.45},
		{Color: s.LightDark(s.Hex("#ffffff"), s.Hex("#18181b")), At: 1},
	},
}

// backdropProgressGradient is the web backdrop's 4px progress fill.
var backdropProgressGradient = ui.LinearGradient{
	Angle: 90, // left -> right
	Stops: []ui.GradientStop{
		{Color: s.Hex("#6c63ff"), At: 0},
		{Color: s.Hex("#2196f3"), At: 1},
	},
}

var playerTopScrim = ui.LinearGradient{
	Angle: 180,
	Stops: []ui.GradientStop{
		{Color: s.RGBA(0, 0, 0, 0.55), At: 0},
		{Color: s.RGBA(0, 0, 0, 0), At: 1},
	},
}

var playerBottomScrim = ui.LinearGradient{
	Angle: 180,
	Stops: []ui.GradientStop{
		{Color: s.RGBA(0, 0, 0, 0), At: 0},
		{Color: s.RGBA(0, 0, 0, 0.72), At: 1},
	},
}

// playerBackdropFade is heroFadeGradient's counterpart on the
// player's black page: the backdrop melts into black, not into the
// theme background.
var playerBackdropFade = ui.LinearGradient{
	Angle: 180,
	Stops: []ui.GradientStop{
		{Color: s.RGBA(0, 0, 0, 0), At: 0},
		{Color: s.RGBA(0, 0, 0, 0.55), At: 0.5},
		{Color: s.RGB(0, 0, 0), At: 1},
	},
}

func (a *App) backdropLayers(url string) { a.backdropLayersFade(url, heroFadeGradient) }

// backdropLayersFade paints the immersive background stack into the
// nearest positioned ancestor: blurred cover-fit backdrop, a uniform
// dark scrim standing in for the web's brightness() filter, then the
// given fade. All layers pass input through so content stacked above
// them stays interactive. No-op without a URL.
func (a *App) backdropLayersFade(url string, fade ui.Gradient) {
	if url == "" {
		return
	}
	sig := a.posterSignal(url, 1280)
	// Scale slightly past the edges so the blur fade never shows a
	// transparent rim (the web does the same with scale(1.03)).
	ui.Box().Style(s.Position(s.Absolute), s.Size(s.Fill), s.Overflow(s.Clip), s.Blur(6), s.Scale(1.05)).
		PassThrough(true).Children(func() {
		ui.Dynamic(func() {
			if bmp := sig.Get(); bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).ObjectPosition(0.5, 0.35).
					Style(s.Width(s.Fill), s.Height(s.Fill)).PassThrough(true)
			}
		})
	})
	ui.Box().Style(s.Position(s.Absolute), s.Size(s.Fill), s.Background(s.RGBA(8, 8, 14, 0.42))).
		PassThrough(true)
	ui.Box().Style(s.Position(s.Absolute), s.Size(s.Fill), ui.GradientFill(fade)).
		PassThrough(true)
}

func heroTitleStyle() s.Attr {
	return s.Of(s.FontSize(func() float32 {
		if compactNow() {
			return 26
		}
		return 36
	}), s.FontWeight(s.Bold), s.MaxLines(2))
}

// logoView shows the transparent title-logo image (contain, at most
// 360x110, left-aligned — mirroring the web's .logo-image), falling
// back to the title text while the bitmap loads or when there is no
// logo / it fails to load. The image signal cannot distinguish
// loading from failure, so a failed logo simply keeps showing the
// title — the web's fallback behavior, minus a brief title flash
// before a loaded logo replaces it.
func (a *App) logoView(url, fallback string) {
	if url == "" {
		ui.Text(fallback).Style(heroTitleStyle())
		return
	}
	sig := a.posterSignal(url, 720)
	ui.Dynamic(func() {
		bmp := sig.Get()
		if bmp == nil {
			ui.Text(fallback).Style(heroTitleStyle())
			return
		}
		// Size from the bitmap's intrinsic aspect, capped like the
		// web's max-width/max-height (never upscaled): a Fill image
		// inside a max-capped box collapses to zero height.
		w, h := ui.ImageSize(bmp)
		if w <= 0 || h <= 0 {
			ui.Text(fallback).Style(heroTitleStyle())
			return
		}
		maxW, maxH := float32(360), float32(110)
		if compactNow() {
			maxW, maxH = 190, 84
		}
		scale := min(maxW/w, maxH/h, 1)
		ui.Image(bmp).Fit(ui.Contain).ObjectPosition(0, 0.5).
			Style(s.Width(w*scale), s.Height(h*scale)).PassThrough(true)
	})
}

// mediaCell is a grid cell: poster, title, meta line, status badge.
// The column fills the grid cell: its width would otherwise be its
// widest child's, and posterFill would shrink the poster to the title.
// compact tightens spacing and type, but keeps the same metadata and
// status badges as the comfortable Web and native cards.
func (a *App) mediaCell(item client.MediaItem, compact bool) {
	m := item
	gap, titleSize, metaSize := float32(6), float32(13), float32(12)
	if compact {
		gap, titleSize, metaSize = 4, 12, 11
	}
	metaStyle := s.Of(s.FontSize(metaSize), s.TextColor(s.Palette.TextMuted))
	ui.Column().Style(s.Gap(gap), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
		a.posterFill(m.Poster(), 480)
		ui.Text(m.Title).Style(s.FontSize(titleSize), s.FontWeight(s.Bold), s.MaxLines(1))
		ui.Text(a.cardMetaLine(&m)).Style(metaStyle)
		if st := m.UserStatus; st != "" && st != "none" {
			mediaStatusBadge(a.T("status."+st), st, compact)
		}
	})
}

// statusColors maps the shared Web status colors to a badge background
// and a dark, readable foreground. Unknown statuses stay neutral.
func statusColors(status string) (s.Color, s.Color) {
	switch status {
	case "watching":
		return s.Hex("#6c63ff"), s.RGB(0, 0, 0)
	case "want_to_watch":
		return s.Hex("#2196f3"), s.RGB(0, 0, 0)
	case "watched":
		return s.Hex("#4caf50"), s.RGB(0, 0, 0)
	case "dropped":
		return s.Hex("#ff6b6b"), s.RGB(0, 0, 0)
	default:
		return s.Palette.Surface, s.Palette.TextMuted
	}
}

// mediaStatusBadge is the compact colored status pill used on media
// cards. It mirrors the Web card: dot + localized label, on its own line
// and with dark text over the shared status colors.
func mediaStatusBadge(label, status string, compact bool) {
	bg, fg := statusColors(status)
	verticalPad, fontSize, dotSize, gap := float32(2), float32(11), float32(6), float32(5)
	if compact {
		verticalPad, fontSize, dotSize, gap = 1, 10, 5, 4
	}
	ui.Row().Style(
		s.AlignSelf(s.Start), s.Align(s.Center), s.Gap(gap), s.Radius(999),
		s.MaxWidth(s.Percent(100)), s.Padding(verticalPad, 7, verticalPad, 6),
		s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.18)), s.Background(bg),
	).Children(func() {
		ui.Box().Style(
			s.Width(dotSize), s.Height(dotSize), s.Radius(999),
			s.NoShrink(true), s.Background(fg),
		)
		ui.Text(label).Style(
			s.FontSize(fontSize), s.FontWeight(s.Bold), s.TextColor(fg),
			s.MaxLines(1), s.Ellipsis("…"), s.MinWidth(0),
		)
	})
}

// mediaGrid renders the standard home poster grid at the comfortable
// density. busy dims the current cards during a filter reload instead of
// blanking them.
func (a *App) mediaGrid(items []client.MediaItem, label string, busy bool) {
	a.mediaGridWithMetrics(items, label, func() bool { return busy }, false, comfortableLibraryGridMetrics(), false)
}

// mediaGridFill is the library grid, which uses the user's density and
// takes the page's remaining height. In a scrolling page (the dashboard)
// mediaGrid keeps its natural content height instead.
//
// items is a signal so a later page can append without remounting the
// grid: remounting would reset the scroll to the top. dim is true while
// a filter reload replaces the current cards; Load more leaves it false
// so the poster wall does not flash.
func (a *App) mediaGridFill(items *ui.Signal[[]client.MediaItem], label string, dim *ui.Signal[bool], fill bool) {
	compact := a.libraryDensity.Get() == libraryDensityCompact
	metrics := a.libraryGridMetrics()
	a.mediaGridWithMetrics(items, label, dim.Get, fill, metrics, compact)
}

func (a *App) mediaGridWithMetrics[V ui.ListValue[client.MediaItem]](items V, label string, busy func() bool, fill bool, metrics libraryGridMetrics, compact bool) {
	picked := ui.NewSignal("")
	grid := ui.GridView(items, func(m client.MediaItem) string { return m.ID }, func(m client.MediaItem, _ ui.ListRow) {
		a.mediaCell(m, compact)
	}).CellSize(metrics.minWidth, a.mediaGridCellHeightFor(metrics)).
		Select(picked).ItemLabel(func(m client.MediaItem) string { return m.Title }).
		OnActivate(func(m client.MediaItem) { a.openMedia(m.ID) }).Label(label)
	attrs := []s.Attr{s.Gap(metrics.gap), s.Padding(4), s.Dynamic(func() s.Attr {
		if busy() {
			return s.Opacity(0.55)
		}
		return s.Opacity(1)
	})}
	if fill {
		attrs = append(attrs, s.Grow(1), s.Height(0))
	}
	grid.Style(attrs...)
	a.openOnTap(picked, a.openMedia)
}

// mediaListFill is the library list: one row per item, poster on the
// left and title, metadata and status on the right.
//
// items is a signal so a later page can append without remounting the
// list: remounting would reset the scroll to the top. dim matches
// mediaGridFill: a filter reload dims the current rows, Load more does not.
func (a *App) mediaListFill(items *ui.Signal[[]client.MediaItem], label string, dim *ui.Signal[bool], fill bool) {
	list := ui.List(items,
		func(m client.MediaItem) string { return m.ID },
		func(m client.MediaItem, _ ui.ListRow) {
			a.mediaListRow(m)
		}).EstimatedRowHeight(140).RowLabel(func(m client.MediaItem) string { return m.Title }).Label(label)
	attrs := []s.Attr{s.Dynamic(func() s.Attr {
		if dim.Get() {
			return s.Opacity(0.55)
		}
		return s.Opacity(1)
	})}
	if fill {
		attrs = append(attrs, s.Grow(1), s.Height(0))
	}
	list.Style(attrs...)
}

func (a *App) mediaListRow(item client.MediaItem) {
	m := item
	ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(8), s.MinWidth(0), s.Width(s.Fill)).
		OnClick(func() { a.openMedia(m.ID) }).
		Children(func() {
			ui.Box().Style(s.Width(80), s.NoShrink(true)).Children(func() {
				a.posterFill(m.Poster(), 320)
			})
			ui.Column().Style(s.Gap(4), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Text(m.Title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.MaxLines(1))
				ui.Text(a.cardMetaLine(&m)).Style(smallMuted, s.MaxLines(1))
				if st := m.UserStatus; st != "" && st != "none" {
					mediaStatusBadge(a.T("status."+st), st, false)
				}
			})
		})
}

// librarySkeleton fills the grid while the first page loads, preserving
// the layout that the real cards will occupy.
func (a *App) librarySkeleton() {
	if a.libraryView.Get() == libraryViewList {
		placeholders := []string{"s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8"}
		ui.List(placeholders, func(id string) string { return id }, func(_ string, _ ui.ListRow) {
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(8)).Children(func() {
				ui.Box().Style(posterBox, s.Width(80), s.AspectRatio(2.0/3.0), s.Background(s.Palette.Surface))
				ui.Column().Style(s.Gap(6), s.Grow(1)).Children(func() {
					ui.Box().Style(s.Width(s.Percent(40)), s.Height(12), s.Radius(3), s.Background(s.Palette.Border))
					ui.Box().Style(s.Width(s.Percent(24)), s.Height(10), s.Radius(3), s.Background(s.Palette.Border))
				})
			})
		}).EstimatedRowHeight(140).Label("library").Style(s.Grow(1), s.Height(0))
		return
	}
	metrics := a.libraryGridMetrics()
	placeholders := []string{"s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8"}
	ui.GridView(placeholders, func(id string) string { return id }, func(_ string, _ ui.ListRow) {
		ui.Column().Style(s.Gap(6), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
			ui.Box().Style(posterBox, s.Width(s.Fill), s.AspectRatio(2.0/3.0), s.Background(s.Palette.Surface))
			ui.Box().Style(s.Width(s.Percent(80)), s.Height(12), s.Radius(3), s.Background(s.Palette.Border))
			ui.Box().Style(s.Width(s.Percent(55)), s.Height(10), s.Radius(3), s.Background(s.Palette.Border))
		})
	}).CellSize(metrics.minWidth, a.mediaGridCellHeightFor(metrics)).Label("library").
		Style(s.Grow(1), s.Height(0), s.Gap(metrics.gap), s.Padding(4))
}

// progressBar renders position/duration as a thin bar plus clock text.
func (a *App) progressBar(pos, dur int) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Grow(1), s.Height(5), s.Radius(3), s.Background(s.Palette.Border)).Children(func() {
			ui.Box().Style(s.Height(5), s.Radius(3), s.Background(s.Palette.Accent),
				s.Width(s.Percent(float32(progressPercent(pos, dur)))))
		})
		ui.Text(clock(pos) + " / " + clock(dur)).Style(smallMuted)
	})
}

// loadingBox and errorBox are the Loading/Errored fallbacks.
func (a *App) loadingBox() func() {
	return func() {
		ui.Text(func() string { return a.T("common.loading") }).Style(muted)
	}
}

func (a *App) errorBox() func(error, func()) {
	return func(err error, reset func()) {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(a.errText(err)).Style(errorStyle)
			ui.Button(func() string { return a.T("common.retry") }).OnClick(reset)
		})
	}
}
