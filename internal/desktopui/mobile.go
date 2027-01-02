package desktopui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

// compactWidth is the content width below which the shell switches to the
// phone layout: no sidebar, a top bar with a back button, and a bottom
// tab bar.
const compactWidth = 760

// compactNow reports whether the window is in the phone layout. It reads
// the window size as a signal, so call it from a binding or a style
// function to follow resizes. A short window is a phone held sideways,
// whose width alone would pass the breakpoint.
func compactNow() bool {
	c := ui.Current()
	if c == nil || tvNow() {
		// A television's on-screen keyboard leaves a short window too.
		return false
	}
	size := c.Size().Get()
	return size.Width < compactWidth || size.Height < 500
}

// tapTarget keeps the controls a thumb presses, or a remote reaches from
// across the room, at least 44 DIPs tall.
func tapTarget() s.Attr {
	return s.MinHeight(func() s.Length {
		if compactNow() || tvNow() {
			return 44
		}
		return 0
	})
}

func (a *App) compact() bool { return compactNow() }

// pagePadStyle is the page's outer padding, tighter on phones and clear of
// the edges a television may cut.
func (a *App) pagePadStyle() s.Attr {
	return s.Padding(func() s.Edges {
		if a.tv {
			return s.Pad(tvEdgeY, tvEdgeX)
		}
		if a.compact() {
			return s.Pad(14, 16)
		}
		return s.Pad(20, 28)
	})
}

// pagePad is the style of a scrolling page: it fills, pads and spaces its
// children.
func (a *App) pagePad() s.Attr {
	return s.Of(s.Grow(1), a.pagePadStyle(), s.Gap(func() float32 {
		if a.compact() {
			return 12
		}
		return 16
	}))
}

// pageContentMaxWidth is the widest a desktop page's content column
// grows; wider windows center the column instead of stretching it.
const pageContentMaxWidth = 1120

// centeredContent bounds a page's content column and centers it in the
// content area. Phones already fit inside the bound; a television keeps
// its full roomy layout.
func (a *App) centeredContent() s.Attr {
	return s.Of(
		s.Width(s.Fill),
		s.MaxWidth(func() s.Length {
			if a.tv {
				return s.Percent(100)
			}
			return pageContentMaxWidth
		}),
		s.AlignSelf(s.Center), s.MinWidth(0),
	)
}

// centeredColumn is a page's content column, centered and spaced like
// the page's padding.
func (a *App) centeredColumn(gap float32) ui.Element {
	return ui.Column().Style(a.centeredContent(), s.Gap(func() float32 {
		if a.compact() {
			return 12
		}
		return gap
	}))
}

// mobileHeader is the phone top bar: back, page title, and nothing else.
func (a *App) mobileHeader() {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(52), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(0, 6), s.Background(s.Palette.Background),
		s.BorderWidth(s.Pad(0, 0, 1, 0)), s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Show(func() bool { return a.router.CanGoBack() }, func() {
			ui.BackButton(a.router).Style(s.HitSlop(12), s.MinWidth(44), s.MinHeight(44))
		})
		ui.Text(func() string { return a.router.Title() }).Style(
			s.Grow(1), s.FontSize(17), s.FontWeight(s.Semibold), s.MaxLines(1), s.Padding(0, 6),
		)
	})
}

// tabIndex is the bottom bar tab a path belongs to: tabs are section
// roots, so a detail page highlights none and a tap on the section's tab
// always returns to it.
func tabIndex(path string) int {
	switch path {
	case "/":
		return 0
	case "/library":
		return 1
	case "/profile":
		return 2
	case "/admin":
		return 3
	}
	return -1
}

// adminPage lists the administration sections: links on a desktop, rows
// a finger can tap on a phone and a remote can walk on a television.
func (a *App) adminPage() {
	entries := []struct{ label, path string }{
		{a.T("admin.libraries"), "/admin/libraries"},
		{a.T("admin.users"), "/admin/users"},
		{a.T("admin.media"), "/admin/media"},
		{a.T("admin.missing"), "/admin/missing"},
		{a.T("admin.permissions"), "/admin/permissions"},
		{a.T("admin.providers"), "/admin/providers"},
		{a.T("admin.system"), "/admin/system"},
		{a.T("admin.settings"), "/admin/settings"},
	}
	ui.Show(func() bool { return a.compact() || a.tv }, func() {
		ui.ScrollView().Style(a.pagePadStyle(), s.Grow(1)).Children(func() {
			ui.Text(func() string { return a.T("admin.title") }).Style(titleStyle)
			mobile.Section("", func() {
				for _, e := range entries {
					mobile.ListRow(mobile.RowOptions{Title: e.label, Disclosure: true}).
						OnClick(func() { a.router.Push(e.path) })
				}
			})
		})
	}, func() {
		ui.Column().Style(a.pagePad()).Children(func() {
			a.centeredColumn(16).Children(func() {
				ui.Text(func() string { return a.T("admin.title") }).Style(titleStyle)
				for _, e := range entries {
					ui.Link(e.label, e.path)
				}
			})
		})
	})
}

type mobileTab struct {
	path  string
	label string
	icon  func(p *ui.Painter, r ui.Rect, color s.Color)
}

// sections are the app's top sections: Home, Library, Profile and, for
// administrators, the Admin hub.
func (a *App) sections() []mobileTab {
	tabs := []mobileTab{
		{path: "/", label: a.T("nav.home"), icon: iconTabHome},
		{path: "/library", label: a.T("nav.library"), icon: iconTabLibrary},
		{path: "/profile", label: a.T("nav.profile"), icon: iconTabProfile},
	}
	if u := a.user.Peek(); u != nil && u.IsAdmin() {
		tabs = append(tabs, mobileTab{path: "/admin", label: a.T("nav.admin"), icon: iconTabAdmin})
	}
	return tabs
}

// mobileTabBar is the phone bottom bar over the sections.
func (a *App) mobileTabBar() {
	tabs := a.sections()
	selected := ui.NewSignal(tabIndex(a.router.Path()))
	ui.Watch(a.router.Path, func(path, _ string) {
		if ix := tabIndex(path); ix >= 0 {
			selected.Set(ix)
		}
	})
	ui.Watch(selected.Get, func(ix, _ int) {
		if ix < 0 || ix >= len(tabs) {
			return
		}
		if want := tabs[ix].path; a.router.Path() != want {
			a.router.Replace(want)
		}
	})
	buttons := make([]mobile.BarButton, 0, len(tabs))
	for i := range tabs {
		buttons = append(buttons, mobile.BarButton{Label: tabs[i].label, Icon: tabs[i].icon})
	}
	mobile.BottomBar(selected, buttons...)
}

// bottomBarHidden reports whether the phone bottom bar stays out of the
// way: playback is immersive, as on the desktop shell.
func (a *App) bottomBarHidden() bool {
	return strings.HasPrefix(a.router.Path(), "/play/")
}

func strokeTabIcon(path func(p *ui.Path, r ui.Rect)) func(p *ui.Painter, r ui.Rect, color s.Color) {
	return func(p *ui.Painter, r ui.Rect, color s.Color) {
		var l ui.Path
		path(&l, r)
		p.StrokePath(&l, 2, color)
	}
}

var (
	iconTabHome = strokeTabIcon(func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+3, r.Y+10).LineTo(r.X+12, r.Y+3).LineTo(r.X+21, r.Y+10).
			MoveTo(r.X+5, r.Y+9).LineTo(r.X+5, r.Y+21).LineTo(r.X+19, r.Y+21).LineTo(r.X+19, r.Y+9)
	})
	iconTabLibrary = strokeTabIcon(func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+3, r.Y+4).LineTo(r.X+10, r.Y+4).LineTo(r.X+10, r.Y+11).LineTo(r.X+3, r.Y+11).Close().
			MoveTo(r.X+14, r.Y+4).LineTo(r.X+21, r.Y+4).LineTo(r.X+21, r.Y+11).LineTo(r.X+14, r.Y+11).Close().
			MoveTo(r.X+3, r.Y+14).LineTo(r.X+10, r.Y+14).LineTo(r.X+10, r.Y+21).LineTo(r.X+3, r.Y+21).Close().
			MoveTo(r.X+14, r.Y+14).LineTo(r.X+21, r.Y+14).LineTo(r.X+21, r.Y+21).LineTo(r.X+14, r.Y+21).Close()
	})
	iconTabProfile = strokeTabIcon(func(p *ui.Path, r ui.Rect) {
		p.Circle(r.X+12, r.Y+8, 4).
			MoveTo(r.X+4, r.Y+21).LineTo(r.X+4, r.Y+19).
			LineTo(r.X+6.5, r.Y+15.5).LineTo(r.X+17.5, r.Y+15.5).LineTo(r.X+20, r.Y+19).LineTo(r.X+20, r.Y+21)
	})
	iconTabAdmin = strokeTabIcon(func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+3, r.Y+6).LineTo(r.X+21, r.Y+6).
			MoveTo(r.X+3, r.Y+12).LineTo(r.X+21, r.Y+12).
			MoveTo(r.X+3, r.Y+18).LineTo(r.X+21, r.Y+18).
			Circle(r.X+8, r.Y+6, 2).Circle(r.X+16, r.Y+12, 2).Circle(r.X+10, r.Y+18, 2)
	})
)
