package desktopui

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

const (
	libraryPageSize           = 60
	libraryImportPollInterval = 2500 * time.Millisecond
	// Grid cells hold a 2:3 poster, title, metadata and a status badge,
	// plus the grid's own cell padding. Their height follows the actual
	// column width, which changes with the window and sidebar.
	libraryGridMinWidth         = 150
	libraryGridGap              = 10
	libraryGridCompactMinWidth  = 100
	libraryGridCompactGap       = 8
	libraryGridCompactMinHeight = 200
	libraryChromeMotionDuration = 200 * time.Millisecond
)

// libraryChromeMotion collapses and fades the library title and filters
// as they hide on the way down the poster wall, and grows them back on
// the way up.
var libraryChromeMotion = &ui.Transition{
	Animation: ui.Animation{Duration: libraryChromeMotionDuration, Ease: ui.EaseOut},
}

func libraryChromeStyle() s.Attr {
	return s.Of(
		s.Gap(14), s.NoShrink(true),
		ui.Animate(libraryChromeMotion),
		s.Enter(s.Collapse(true), s.Opacity(0)),
		s.Exit(s.Collapse(true), s.Opacity(0)),
	)
}

type libraryGridMetrics struct {
	minWidth  float32
	gap       float32
	minHeight float32
}

func comfortableLibraryGridMetrics() libraryGridMetrics {
	return libraryGridMetrics{
		minWidth:  libraryGridMinWidth,
		gap:       libraryGridGap,
		minHeight: 260,
	}
}

// libraryGridMetrics returns the current density's cell sizing.
func (a *App) libraryGridMetrics() libraryGridMetrics {
	if a.libraryDensity.Get() == libraryDensityCompact {
		return libraryGridMetrics{
			minWidth:  libraryGridCompactMinWidth,
			gap:       libraryGridCompactGap,
			minHeight: libraryGridCompactMinHeight,
		}
	}
	return comfortableLibraryGridMetrics()
}

// mediaGridCellHeightFor measures a fixed-height grid row from the same
// width its auto-fill columns will use.
func (a *App) mediaGridCellHeightFor(metrics libraryGridMetrics) float32 {
	c := ui.Current()
	if c == nil {
		return 330
	}
	size := c.Size().Get()
	width := size.Width
	if !a.compact() {
		width -= 208 // sidebar
		width -= 56  // page padding
		width = min(width, pageContentMaxWidth)
	} else {
		width -= 32 // phone page padding
	}
	width -= 8 // grid padding
	cols := max(1, int((width+metrics.gap)/(metrics.minWidth+metrics.gap)))
	cellWidth := (width - metrics.gap*float32(cols-1)) / float32(cols)
	return max(metrics.minHeight, cellWidth*1.5+70)
}

// filterWidth sizes a library filter: across the page on a phone, and on a
// television narrow enough for the filters to share a row.
func (a *App) filterWidth(desktop, tv s.Length) s.Attr {
	return s.Width(func() s.Length {
		switch {
		case a.tv:
			return tv
		case a.compact():
			return s.Fill
		}
		return desktop
	})
}

type libraryState struct {
	query   *ui.Signal[string]
	typeIx  *ui.Signal[int]
	status  *ui.Signal[string]
	genre   *ui.Signal[string]
	sort    *ui.Signal[string]
	library *ui.Signal[string]
	items   *ui.Signal[[]client.MediaItem]
	page    *ui.Signal[int]
	total   *ui.Signal[int]
	busy    *ui.Signal[bool]
	// reloading dims the current cards while a filter reload replaces
	// them. Load more leaves the cards at full opacity so the poster
	// wall does not flash.
	reloading *ui.Signal[bool]
	errTxt    *ui.Signal[string]
	genres    *ui.Signal[[]string]
	libraries *ui.Signal[[]client.Library]

	// reloadPending records a filter change that arrived while a request
	// was in flight; the next callback reruns the query with the latest
	// filters instead of silently dropping it.
	reloadPending bool

	// chromeHidden hides the title and filters while the poster wall is
	// scrolled down, and shows them again on the way back up. The hide
	// and show collapse and fade over libraryChromeMotionDuration.
	chromeHidden *ui.Signal[bool]
}

func (a *App) libraryPage() {
	st := &libraryState{
		query:        ui.NewSignal(""),
		typeIx:       ui.NewSignal(0),
		status:       ui.NewSignal(""),
		genre:        ui.NewSignal(""),
		sort:         ui.NewSignal("title_asc"),
		library:      ui.NewSignal(""),
		items:        ui.NewSignalFunc[[]client.MediaItem](nil, nil),
		page:         ui.NewSignal(0),
		total:        ui.NewSignal(0),
		busy:         ui.NewSignal(false),
		reloading:    ui.NewSignal(false),
		errTxt:       ui.NewSignal(""),
		genres:       ui.NewSignalFunc[[]string]([]string{""}, nil),
		libraries:    ui.NewSignalFunc[[]client.Library](nil, nil),
		chromeHidden: ui.NewSignal(false),
	}
	ctx := ui.Current()
	params := func(page int) client.ListParams {
		typ := ""
		switch st.typeIx.Peek() {
		case 1:
			typ = "movie"
		case 2:
			typ = "show"
		}
		return client.ListParams{
			Type: typ, Query: st.query.Peek(), Genre: st.genre.Peek(),
			LibraryID: st.library.Peek(),
			Sort:      st.sort.Peek(), Page: page, PageSize: libraryPageSize,
		}
	}
	fetchPage := func(page int) (*client.MediaList, error) {
		if st.status.Peek() != "" {
			return a.api.ListByStatus(context.Background(), st.status.Peek(), page, libraryPageSize, st.library.Peek())
		}
		return a.api.ListMedia(context.Background(), params(page))
	}
	var reload func()
	reload = func() {
		if st.busy.Peek() {
			st.reloadPending = true
			return
		}
		st.busy.Set(true)
		st.reloading.Set(true)
		st.reloadPending = false
		var list *client.MediaList
		a.mutate(func() error {
			var err error
			list, err = fetchPage(1)
			return err
		}, func(err error) {
			if st.reloadPending {
				st.reloadPending = false
				st.busy.Set(false)
				st.reloading.Set(false)
				reload()
				return
			}
			st.busy.Set(false)
			st.reloading.Set(false)
			if err != nil {
				st.errTxt.Set(a.errText(err))
				return
			}
			st.errTxt.Set("")
			st.items.Set(list.Items)
			st.total.Set(list.Total)
			st.page.Set(1)
		})
	}
	loadMore := func() {
		if st.busy.Peek() {
			return
		}
		st.busy.Set(true)
		nextPage := st.page.Peek() + 1
		var list *client.MediaList
		a.mutate(func() error {
			var err error
			list, err = fetchPage(nextPage)
			return err
		}, func(err error) {
			st.busy.Set(false)
			if err != nil {
				st.errTxt.Set(a.errText(err))
				return
			}
			st.errTxt.Set("")
			if len(list.Items) == 0 {
				st.total.Set(len(st.items.Peek()))
				return
			}
			st.items.Set(append(st.items.Peek(), list.Items...))
			st.page.Set(nextPage)
		})
	}
	var genreList []string
	a.mutate(func() error {
		var err error
		genreList, err = a.api.Genres(context.Background(), client.ListParams{})
		return err
	}, func(error) {
		if genreList != nil {
			st.genres.Set(append([]string{""}, genreList...))
		}
	})
	var libraries []client.Library
	a.mutate(func() error {
		var err error
		libraries, err = a.api.Libraries(context.Background())
		return err
	}, func(err error) {
		if err == nil {
			st.libraries.Set(libraries)
		}
	})
	reload()
	// Watch runs apply once with the current value. Those first calls
	// are the page opening, not a filter change: reloading again would
	// discard the first page, then the search debounce would fetch a
	// third time and dim the poster wall after it had already appeared.
	watchingFilters := false
	reloadFromFilter := func() {
		if watchingFilters {
			reload()
		}
	}
	ui.Watch(st.typeIx.Get, func(_, _ int) { reloadFromFilter() })
	// cancel stops the pending debounced catalog reload. Status mode has
	// no query parameter, so a late catalog timer must not fire while a
	// status is active.
	var cancel func()
	ui.Watch(st.status.Get, func(status, _ string) {
		if !watchingFilters {
			return
		}
		if cancel != nil {
			cancel()
		}
		// /by-status has no query or genre parameter; clear the hidden
		// catalog filters so they do not reappear when status is cleared.
		if status != "" && st.query.Peek() != "" {
			st.query.Set("")
		}
		if st.genre.Peek() != "" {
			st.genre.Set("")
		}
		reload()
	})
	ui.Watch(st.genre.Get, func(_, _ string) { reloadFromFilter() })
	ui.Watch(st.sort.Get, func(_, _ string) { reloadFromFilter() })
	ui.Watch(st.library.Get, func(_, _ string) { reloadFromFilter() })
	ui.Watch(st.query.Get, func(_, _ string) {
		if !watchingFilters {
			return
		}
		if cancel != nil {
			cancel()
		}
		cancel = ctx.After(350*time.Millisecond, func() {
			if st.status.Peek() == "" {
				reload()
			}
		})
	})
	watchingFilters = true

	// Poll active imports only while this page is mounted. A transition
	// back to zero active jobs triggers one final reconciliation refresh.
	hadActiveImport := false
	var pollImports func()
	pollImports = func() {
		if ui.Untrack(a.router.Path) != "/library" {
			return
		}
		var jobs []client.ImportJob
		a.mutate(func() error {
			var err error
			jobs, err = a.api.ActiveImportJobs(context.Background())
			return err
		}, func(err error) {
			if ui.Untrack(a.router.Path) != "/library" {
				return
			}
			if err == nil {
				active := false
				for _, job := range jobs {
					if st.library.Peek() == "" || job.LibraryID == st.library.Peek() {
						active = true
						break
					}
				}
				if active || hadActiveImport {
					reload()
				}
				hadActiveImport = active
			}
			ctx.After(libraryImportPollInterval, pollImports)
		})
	}
	ctx.After(libraryImportPollInterval, pollImports)

	ui.Column().Style(s.Grow(1), a.pagePadStyle(), s.Gap(14), s.MinWidth(0)).
		OnScroll(func(ev ui.ScrollEvent) bool {
			noteLibraryChromeScroll(st, ev.DY)
			return false
		}).
		Children(func() {
			a.centeredColumn(14).Style(s.Grow(1)).Children(func() {
				ui.Show(func() bool { return !st.chromeHidden.Get() }, func() {
					ui.Column().Style(libraryChromeStyle()).Children(func() {
						ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
							ui.Text(func() string { return a.T("library.title") }).Style(titleStyle)
							ui.Spacer()
							ui.Text(func() string {
								return a.T("library.count", "count", st.total.Get())
							}).Style(smallMuted)
						})
						filterRow := s.Of(s.Gap(12), s.Align(s.Center), s.Wrap(true))
						if a.tv {
							filterRow = s.Of(s.Gap(12), s.Align(s.Center), s.Overflow(s.ScrollX), s.Wrap(false), s.Padding(4, 2))
						}
						ui.Row().Style(filterRow).Children(func() {
							ui.Show(func() bool { return st.status.Get() == "" }, func() {
								ui.SearchField(st.query).Placeholder(func() string { return a.T("library.search") }).Label("Search").Style(a.filterWidth(280, 180))
							})
							ui.Show(func() bool { return len(st.libraries.Get()) > 1 }, func() {
								ids := make([]string, 1, 1+len(st.libraries.Get()))
								for _, lib := range st.libraries.Get() {
									ids = append(ids, lib.ID)
								}
								a.selectNamed(st.library, ids, func(v string) string {
									if v == "" {
										return a.T("library.allLibraries")
									}
									for _, lib := range st.libraries.Get() {
										if lib.ID == v {
											return lib.Name
										}
									}
									return v
								}).Label("Library").Style(a.filterWidth(170, 150))
							})
							a.selectNamed(st.status, []string{"", "watching", "want_to_watch", "watched", "dropped"}, func(v string) string {
								if v == "" {
									return a.T("library.typeAll")
								}
								return a.T("status." + v)
							}).Label("Status").Style(a.filterWidth(160, 120))
							ui.Show(func() bool { return st.status.Get() == "" }, func() {
								if a.tv {
									a.tvTypeSelect(st.typeIx)
								} else {
									ui.Segmented(st.typeIx,
										a.T("library.typeAll"), a.T("library.typeMovie"), a.T("library.typeShow")).Label("Type")
								}
								a.selectNamed(st.genre, st.genres, func(v string) string {
									if v == "" {
										return a.T("library.allGenres")
									}
									return v
								}).Label("Genre").Style(a.filterWidth(180, 130))
								a.selectNamed(st.sort, []string{"title_asc", "year_desc", "year_asc", "rating_desc", "created_desc"}, func(v string) string {
									switch v {
									case "year_desc":
										return a.T("library.sortYearDesc")
									case "year_asc":
										return a.T("library.sortYearAsc")
									case "rating_desc":
										return a.T("library.sortRatingDesc")
									case "created_desc":
										return a.T("library.sortRecent")
									}
									return a.T("library.sortTitleAsc")
								}).Label("Sort").Style(a.filterWidth(170, 130))
							})
						})
					})
				})
				if a.tv {
					ui.Text(st.errTxt).Style(errorStyle)
					ui.Show(func() bool { return st.page.Get() == 0 && st.errTxt.Get() == "" }, a.loadingBox())
					ui.Show(func() bool { return st.page.Get() > 0 && len(st.items.Get()) == 0 }, func() {
						ui.Text(a.T("library.empty")).Style(muted)
					})
					a.tvLibraryGrid(st, loadMore)
					return
				}
				ui.Text(st.errTxt).Style(errorStyle)
				// Keep the grid or list mounted across Load more. Rebuilding it
				// from a Dynamic that reads items or busy resets the scroll.
				ui.Show(func() bool { return len(st.items.Get()) == 0 && st.page.Get() == 0 }, a.librarySkeleton)
				ui.Show(func() bool { return st.page.Get() > 0 && len(st.items.Get()) == 0 }, func() {
					ui.Text(func() string { return a.T("library.empty") }).Style(muted)
				})
				ui.Show(func() bool {
					return len(st.items.Get()) > 0 && a.libraryView.Get() == libraryViewList
				}, func() {
					a.mediaListFill(st.items, "library", st.reloading, true)
				})
				ui.Show(func() bool {
					return len(st.items.Get()) > 0 && a.libraryView.Get() != libraryViewList
				}, func() {
					a.mediaGridFill(st.items, "library", st.reloading, true)
				})
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Button(func() string { return a.T("library.loadMore") }).Label("Load more").
						Style(tapTarget()).Disabled(func() bool {
						return st.busy.Get() || st.total.Get()-len(st.items.Get()) == 0
					}).OnClick(loadMore)
					ui.Show(st.busy.Get, func() {
						ui.Text(func() string { return a.T("common.loading") }).Style(smallMuted)
					})
				})
			})
		})
}

// noteLibraryChromeScroll hides the library title and filters when the
// poster wall scrolls down, and shows them again when it scrolls up.
// The chrome then collapses or grows back with a short transition.
func noteLibraryChromeScroll(st *libraryState, dy float32) {
	if dy > 0 && !st.chromeHidden.Peek() {
		st.chromeHidden.Set(true)
		return
	}
	if dy < 0 && st.chromeHidden.Peek() {
		st.chromeHidden.Set(false)
	}
}
