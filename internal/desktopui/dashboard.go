package desktopui

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

func (a *App) dashboardPage() {
	cont := ui.NewAsync(func() string { return "continue" }, func(ctx context.Context, _ string) ([]client.MediaItem, error) {
		return a.api.ContinueWatching(ctx)
	})
	recent := ui.NewAsync(func() string { return "recent" }, func(ctx context.Context, _ string) (*client.MediaList, error) {
		return a.api.ListMedia(ctx, client.ListParams{Sort: "created_desc", Page: 1, PageSize: 12})
	})

	ui.ScrollView().Style(a.pagePad()).Children(func() {
		ui.Text(func() string { return a.T("dashboard.title") }).Style(titleStyle)
		ui.Text(func() string { return a.T("dashboard.continueWatching") }).Style(sectionStyle)
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					a.continueRows(cont.Get())
				})
			})
		})
		ui.Text(func() string { return a.T("dashboard.recentlyAdded") }).Style(sectionStyle)
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					list := recent.Get()
					if list == nil || len(list.Items) == 0 {
						ui.Text(func() string {
							if a.lan {
								return a.T("admin.libraries.serverSide")
							}
							return a.T("dashboard.empty")
						}).Style(muted)
						return
					}
					picked := ui.NewSignal("")
					ui.GridView(list.Items, func(m client.MediaItem) string { return m.ID }, func(m client.MediaItem, _ ui.ListRow) {
						a.mediaCell(m)
					}).CellSize(150, 300).Select(picked).ItemLabel(func(m client.MediaItem) string { return m.Title }).
						OnActivate(func(m client.MediaItem) { a.openMedia(m.ID) }).Label("recent")
					a.openOnTap(picked, a.openMedia)
				})
			})
		})
	})
}

func (a *App) continueRows(items []client.MediaItem) {
	if len(items) == 0 {
		ui.Text(func() string { return a.T("dashboard.nothingToContinue") }).Style(muted)
		return
	}
	for i := range items {
		item := items[i]
		dur := 0
		if item.Duration != nil {
			dur = *item.Duration
		}
		ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Padding(8, 0)).Children(func() {
			a.posterView(item.Poster(), 240, 54, 80)
			ui.Column().Style(s.Grow(1), s.Gap(4), s.MinWidth(0)).Children(func() {
				ui.Text(item.Title).Style(s.FontWeight(s.Bold), s.MaxLines(1))
				a.progressBar(item.Position, dur)
			})
			// Resume directly: the embedded player seeks to the saved
			// position on open, so no detail-page detour is needed.
			ui.Button(func() string { return a.T("player.play") }).Label("Continue " + item.Title).
				OnClick(func() { a.router.Push("/play/" + item.ID) })
		})
	}
}
