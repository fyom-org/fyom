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

// cardMetaLine joins year and type only, for Library/Home cards
// (no duration on cards; detail and player pages keep it via metaLine).
func (a *App) cardMetaLine(item *client.MediaItem) string {
	return a.metaLineMode(item, false)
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
func (a *App) mediaCell(item client.MediaItem) {
	m := item
	ui.Column().Style(s.Gap(6), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
		a.posterFill(m.Poster(), 480)
		ui.Text(m.Title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.MaxLines(1))
		ui.Text(a.cardMetaLine(&m)).Style(smallMuted)
		if st := m.UserStatus; st != "" && st != "none" {
			ui.Text(a.T("status." + st)).Style(smallMuted)
		}
	})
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
