package desktopui

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// A television is watched from across the room with a remote: arrows, OK
// and Back. Its window is 960x540 DIPs whatever the panel's resolution,
// so it is neither the phone layout nor the desktop's.

const (
	tvRailWidth    = 92
	tvCardMinWidth = 132
	tvCardGap      = 16
	// tvEdge keeps content off the border some televisions cut (overscan).
	tvEdgeX = 32
	tvEdgeY = 24
)

// tvTheme is dark, as a room with a television on, and rings the focus
// strongly enough to find it from the sofa.
var tvTheme = func() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#0e0f14")
	t.Surface = s.Hex("#1d1f27")
	t.Focus = s.Hex("#ffffff")
	t.FocusRingWidth = 3
	t.FocusRingOffset = 2
	t.FontSize = 16
	return t
}()

// useTV sets the window up for a remote.
func useTV() {
	c := ui.Current()
	c.SetTheme(tvTheme)
	c.SetSpatialFocus(true)
}

// tvNow reports whether the window is a television's, for styles and
// helpers outside an App.
func tvNow() bool {
	c := ui.Current()
	return c != nil && c.Theme() == tvTheme
}

// tvCardStyle lifts the card with the focus over its neighbors.
var tvCardStyle = s.Of(
	s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Start), s.NoShrink(true),
	s.Padding(0), s.Gap(6), s.Radius(8),
	s.FocusVisible(s.Scale(1.05)),
	ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Pose: true}),
)

// tvShell is the signed-in layout: a rail of sections beside the page.
func (a *App) tvShell() {
	// Back on a section goes home before it leaves the app. Registered
	// only there, so that on Home the system takes Back.
	ui.Show(func() bool { return tabIndex(a.router.Path()) > 0 && !a.router.CanGoBack() }, func() {
		ui.Shortcut(0, ui.KeyEscape, func() { a.router.Reset("/") })
	})
	ui.Row().Style(fill, s.Align(s.Stretch)).Children(func() {
		ui.Show(func() bool { return !a.playerChromeHidden() }, a.tvRail)
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			a.router.View(a.page)
		})
	})
}

func (a *App) tvRail() {
	ui.Column().Style(
		s.Width(tvRailWidth), s.NoShrink(true), s.Gap(10), s.Justify(s.Center),
		s.Padding(tvEdgeY, 10), s.Background(s.Palette.Surface),
	).Children(func() {
		for _, tab := range a.sections() {
			ui.ButtonBase().Label(tab.label).Style(
				s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
				s.Width(s.Fill), s.Height(62), s.Gap(4), s.Padding(4), s.Radius(10),
				s.Background(func() s.Color {
					if sectionOf(a.router.Path()) == tab.path {
						return s.RGBA(255, 255, 255, 0.14)
					}
					return s.RGBA(255, 255, 255, 0)
				}),
			).Children(func() {
				ui.Box().Style(s.Width(24), s.Height(24)).Draw(func(p *ui.Painter, r ui.Rect) {
					tab.icon(p, r, s.Palette.Text)
				})
				ui.Text(tab.label).Style(s.FontSize(12), s.MaxLines(1))
			}).OnClick(func() {
				if a.router.Path() != tab.path {
					a.router.Reset(tab.path)
				}
			})
		}
	})
}

// sectionOf is the rail's section a path belongs to.
func sectionOf(path string) string {
	switch {
	case strings.HasPrefix(path, "/admin"):
		return "/admin"
	case strings.HasPrefix(path, "/media/"):
		return "/library"
	}
	return path
}

// tvHome is the home page's shelves, loaded together: the focus starts on
// the first card, which must not move under it as another shelf arrives.
type tvHome struct {
	cont   []client.MediaItem
	recent []client.MediaItem
}

func (a *App) fetchTVHome(ctx context.Context) (*tvHome, error) {
	home := &tvHome{}
	contErr := make(chan error, 1)
	go func() {
		var err error
		home.cont, err = a.api.ContinueWatching(ctx)
		contErr <- err
	}()
	list, err := a.api.ListMedia(ctx, client.ListParams{Sort: "created_desc", Page: 1, PageSize: 20})
	if cerr := <-contErr; err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	home.recent = list.Items
	return home, nil
}

func (a *App) tvDashboardPage() {
	home := ui.NewAsync(func() string { return "home" }, func(ctx context.Context, _ string) (*tvHome, error) {
		return a.fetchTVHome(ctx)
	})
	ui.ScrollView().Style(s.Grow(1), a.pagePadStyle(), s.Gap(4)).Children(func() {
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					h := home.Get()
					if h == nil {
						return
					}
					focused := false
					first := func(card ui.Element) {
						if !focused {
							focused = true
							card.AutoFocus()
						}
					}
					if len(h.cont) != 0 {
						a.tvShelf("dashboard.continueWatching", func() {
							for _, item := range h.cont {
								first(a.continueCard(item))
							}
						})
					}
					if len(h.recent) == 0 {
						ui.Text(a.T("admin.libraries.serverSide")).Style(muted)
						return
					}
					a.tvShelf("dashboard.recentlyAdded", func() {
						for _, item := range h.recent {
							first(a.tvCard(item, func() s.Length { return 148 }))
						}
					})
				})
			})
		})
	})
}

// tvShelf is a titled row of cards the arrows run along. Its padding
// leaves room for the focused card's ring and lift, which it would clip.
func (a *App) tvShelf(title string, cards func()) {
	ui.Text(a.T(title)).Style(s.FontSize(18), s.FontWeight(s.Bold))
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Start), s.Overflow(s.ScrollX), s.NoShrink(true),
		s.Gap(tvCardGap), s.Padding(12, 10, 14),
	).Children(cards)
}

// tvCard is a poster the remote opens with OK.
func (a *App) tvCard(item client.MediaItem, width func() s.Length) ui.Element {
	return ui.ButtonBase().Label(item.Title).Style(tvCardStyle, s.Width(width)).Children(func() {
		a.posterFill(item.Poster(), 480)
		ui.Text(item.Title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.MaxLines(1))
		ui.Text(a.cardMetaLine(&item)).Style(smallMuted, s.MaxLines(1))
		if st := item.UserStatus; st != "" && st != "none" {
			mediaStatusBadge(a.T("status."+st), st, false)
		}
	}).OnClick(func() { a.openMedia(item.ID) })
}

// tvEpisodes lists a show's episodes as whole rows OK opens, where the
// other layouts have a button at the end of each.
func (a *App) tvEpisodes(eps []client.MediaItem) {
	for _, ep := range eps {
		ui.ButtonBase().Label("Play "+ep.Title).Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Width(s.Fill),
			s.Gap(14), s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Surface),
		).Children(func() {
			a.posterView(ep.Poster(), 240, 54, 80)
			ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(0), s.Align(s.Start)).Children(func() {
				title := ep.Title
				if code := episodeCode(ep.Season, ep.Episode); code != "" {
					title = code + " · " + title
				}
				ui.Text(title).Style(s.FontWeight(s.Bold), s.MaxLines(1))
				ui.Text(a.metaLine(&ep)).Style(smallMuted)
			})
		}).OnClick(func() { a.openMedia(ep.ID) })
	}
}

// tvRow is a row of the library: GridView moves a selection inside one
// focus stop and wraps at its sides, which would keep a remote from the
// rail and the filters, so each card takes the focus itself.
type tvRow struct {
	key   string
	items []client.MediaItem
}

func tvRows(items []client.MediaItem, cols int) []tvRow {
	rows := make([]tvRow, 0, (len(items)+cols-1)/cols)
	for start := 0; start < len(items); start += cols {
		row := tvRow{items: items[start:min(start+cols, len(items))]}
		var key strings.Builder
		for _, item := range row.items {
			key.WriteString(item.ID + ":" + item.UserStatus + "|")
		}
		row.key = key.String()
		rows = append(rows, row)
	}
	return rows
}

// tvGridCols and tvGridCardWidth share the width beside the rail.
func tvGridWidth() float32 {
	return ui.Current().Size().Get().Width - tvRailWidth - 2*tvEdgeX - 2*10
}

func tvGridCols() int {
	return max(1, int((tvGridWidth()+tvCardGap)/(tvCardMinWidth+tvCardGap)))
}

func tvGridCardWidth() s.Length {
	cols := float32(tvGridCols())
	return s.Length((tvGridWidth() - tvCardGap*(cols-1)) / cols)
}

// tvLibraryGrid shows the library's items and loads more as the focus
// nears the end. It follows the items, so a page more keeps the focus and
// the scroll where they are.
func (a *App) tvLibraryGrid(st *libraryState, loadMore func()) {
	focused := false
	ui.List(func() []tvRow { return tvRows(st.items.Get(), tvGridCols()) },
		func(r tvRow) string { return r.key },
		func(r tvRow, _ ui.ListRow) {
			ui.Row().Style(s.Gap(tvCardGap), s.Align(s.Start), s.Padding(10)).Children(func() {
				for _, item := range r.items {
					card := a.tvCard(item, tvGridCardWidth)
					if !focused {
						focused = true
						card.AutoFocus()
					}
				}
			})
		}).EstimatedRowHeight(260).NearEnd(2).EndReached(func(int) {
		if len(st.items.Peek()) < st.total.Peek() {
			loadMore()
		}
	}).Label("library").Style(s.Grow(1), s.Height(0))
}

// selectNamed is SelectNamed, except on a television: there a select
// opens on OK alone, so Down and Up keep walking the page.
func (a *App) selectNamed[V ui.ListValue[string]](selected *ui.Signal[string], options V, name func(string) string) ui.Element {
	if a.tv {
		return tvSelectNamed(selected, options, name)
	}
	return ui.SelectNamed(selected, options, name)
}

func stringOptions[V ui.ListValue[string]](v V) []string {
	switch x := any(v).(type) {
	case []string:
		return x
	case func() []string:
		return x()
	case *ui.Signal[[]string]:
		return x.Get()
	}
	return nil
}

func optionName(name func(string) string, v string) string {
	if name == nil {
		return v
	}
	return name(v)
}

// tvSelectNamed is a value a remote opens with OK. The framework select
// opens on Down, which would trap the focus as it walks a page.
func tvSelectNamed[V ui.ListValue[string]](selected *ui.Signal[string], options V, name func(string) string) ui.Element {
	open := ui.NewSignal(false)
	shown := func() string { return optionName(name, selected.Get()) }
	btn := ui.ButtonBase().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.MinHeight(44), s.MinWidth(140), s.Padding(0, 14), s.Radius(10), s.Gap(10),
		s.Background(s.Palette.Surface),
	).Children(func() {
		ui.Text(shown).Style(s.MaxLines(1), s.Grow(1), s.MinWidth(0))
		ui.Text("▾").Style(s.TextColor(s.Palette.TextMuted))
	}).OnClick(func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(s.Width(440), s.MaxHeight(420), s.Padding(tvEdgeY, 20), s.Gap(8),
			s.Background(s.Palette.Background), s.Radius(12))
		ui.Text(shown).Style(s.FontSize(20), s.FontWeight(s.Bold), s.MaxLines(1))
		ui.ScrollView().Style(s.Grow(1), s.Gap(6)).Children(func() {
			cur := selected.Peek()
			for _, o := range stringOptions(options) {
				o := o
				label := optionName(name, o)
				row := ui.ButtonBase().Label(label).Style(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
					s.Width(s.Fill), s.MinHeight(48), s.Padding(0, 14), s.Radius(10),
					s.Background(s.Palette.Surface),
				).Children(func() {
					ui.Text(label).Style(s.MaxLines(1), s.Grow(1))
					if o == selected.Get() {
						ui.Text("✓")
					}
				}).OnClick(func() {
					selected.Set(o)
					btn.SetChanged()
					open.Set(false)
				})
				if o == cur {
					row.AutoFocus()
				}
			}
		})
	})
	return btn
}

// tvTypeSelect is the library type as a list OK opens: a segmented
// control would change the type as the arrows pass over it.
func (a *App) tvTypeSelect(typeIx *ui.Signal[int]) {
	labels := []string{a.T("library.typeAll"), a.T("library.typeMovie"), a.T("library.typeShow")}
	open := ui.NewSignal(false)
	shown := func() string {
		ix := typeIx.Get()
		if ix < 0 || ix >= len(labels) {
			return labels[0]
		}
		return labels[ix]
	}
	btn := ui.ButtonBase().Label("Type").Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.MinHeight(44), s.MinWidth(120), s.Padding(0, 14), s.Radius(10), s.Gap(10),
		s.Background(s.Palette.Surface),
	).Children(func() {
		ui.Text(shown).Style(s.MaxLines(1))
		ui.Text("▾").Style(s.TextColor(s.Palette.TextMuted))
	}).OnClick(func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Padding(tvEdgeY, 20), s.Gap(8),
			s.Background(s.Palette.Background), s.Radius(12))
		ui.Text(shown).Style(s.FontSize(20), s.FontWeight(s.Bold))
		for i, label := range labels {
			i, label := i, label
			row := ui.ButtonBase().Label(label).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Width(s.Fill), s.MinHeight(48), s.Padding(0, 14), s.Radius(10),
				s.Background(s.Palette.Surface),
			).Children(func() {
				ui.Text(label)
				if typeIx.Get() == i {
					ui.Text("✓")
				}
			}).OnClick(func() {
				typeIx.Set(i)
				btn.SetChanged()
				open.Set(false)
			})
			if typeIx.Peek() == i {
				row.AutoFocus()
			}
		}
	})
}
