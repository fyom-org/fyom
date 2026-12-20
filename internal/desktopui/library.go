package desktopui

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

const libraryPageSize = 60

type libraryState struct {
	query  *ui.Signal[string]
	typeIx *ui.Signal[int]
	genre  *ui.Signal[string]
	sort   *ui.Signal[string]
	items  *ui.Signal[[]client.MediaItem]
	page   *ui.Signal[int]
	total  *ui.Signal[int]
	busy   *ui.Signal[bool]
	errTxt *ui.Signal[string]
	genres *ui.Signal[[]string]
}

func (a *App) libraryPage() {
	st := &libraryState{
		query:  ui.NewSignal(""),
		typeIx: ui.NewSignal(0),
		genre:  ui.NewSignal(""),
		sort:   ui.NewSignal("title_asc"),
		items:  ui.NewSignalFunc[[]client.MediaItem](nil, nil),
		page:   ui.NewSignal(0),
		total:  ui.NewSignal(0),
		busy:   ui.NewSignal(false),
		errTxt: ui.NewSignal(""),
		genres: ui.NewSignalFunc[[]string]([]string{""}, nil),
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
			Sort: st.sort.Peek(), Page: page, PageSize: libraryPageSize,
		}
	}
	reload := func() {
		if st.busy.Peek() {
			return
		}
		st.busy.Set(true)
		p := params(1)
		var list *client.MediaList
		a.mutate(func() error {
			var err error
			list, err = a.api.ListMedia(context.Background(), p)
			return err
		}, func(err error) {
			st.busy.Set(false)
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
		p := params(st.page.Peek() + 1)
		var list *client.MediaList
		a.mutate(func() error {
			var err error
			list, err = a.api.ListMedia(context.Background(), p)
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
			st.page.Set(p.Page)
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
	reload()
	ui.Watch(st.typeIx.Get, func(_, _ int) { reload() })
	ui.Watch(st.genre.Get, func(_, _ string) { reload() })
	ui.Watch(st.sort.Get, func(_, _ string) { reload() })
	var cancel func()
	ui.Watch(st.query.Get, func(_, _ string) {
		if cancel != nil {
			cancel()
		}
		cancel = ctx.After(350*time.Millisecond, reload)
	})

	ui.Column().Style(s.Grow(1), a.pagePadStyle(), s.Gap(14), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return a.T("library.title") }).Style(titleStyle)
			ui.Spacer()
			ui.Text(func() string {
				return a.T("library.count", "count", st.total.Get())
			}).Style(smallMuted)
		})
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.SearchField(st.query).Placeholder(func() string { return a.T("library.search") }).Label("Search").Style(s.Width(func() s.Length {
				if a.compact() {
					return s.Fill
				}
				return 280
			}))
			ui.Segmented(st.typeIx,
				a.T("library.typeAll"), a.T("library.typeMovie"), a.T("library.typeShow")).Label("Type")
			ui.SelectNamed(st.genre, st.genres, func(v string) string {
				if v == "" {
					return a.T("library.allGenres")
				}
				return v
			}).Label("Genre").Style(s.Width(func() s.Length {
				if a.compact() {
					return s.Fill
				}
				return 180
			}))
			ui.SelectNamed(st.sort, []string{"title_asc", "year_desc", "year_asc", "rating_desc", "created_desc"}, func(v string) string {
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
			}).Label("Sort").Style(s.Width(func() s.Length {
				if a.compact() {
					return s.Fill
				}
				return 170
			}))
		})
		ui.Text(st.errTxt).Style(errorStyle)
		ui.Dynamic(func() {
			if len(st.items.Get()) == 0 && st.page.Get() == 0 {
				ui.Text(func() string { return a.T("common.loading") }).Style(muted)
				return
			}
			if len(st.items.Get()) == 0 {
				ui.Text(func() string { return a.T("library.empty") }).Style(muted)
				return
			}
			picked := ui.NewSignal("")
			ui.GridView(st.items, func(m client.MediaItem) string { return m.ID }, func(m client.MediaItem, _ ui.ListRow) {
				a.mediaCell(m)
			}).CellSize(150, 300).Select(picked).ItemLabel(func(m client.MediaItem) string { return m.Title }).
				OnActivate(func(m client.MediaItem) { a.openMedia(m.ID) }).Label("library").
				Style(s.Grow(1), s.Height(0), s.Gap(10), s.Padding(4))
			a.openOnTap(picked, a.openMedia)
		})
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Button(func() string { return a.T("library.loadMore") }).Label("Load more").
				Style(tapTarget()).Disabled(func() bool {
				return st.busy.Get() || st.total.Get()-len(st.items.Get()) == 0
			}).OnClick(loadMore)
			if st.busy.Get() {
				ui.Text(func() string { return a.T("common.loading") }).Style(smallMuted)
			}
		})
	})
}
