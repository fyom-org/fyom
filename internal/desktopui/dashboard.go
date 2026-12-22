package desktopui

import (
	"context"
	"fmt"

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
	ui.Row().ScrollSnap(s.SnapProximity).Style(
		s.Width(s.Fill), s.Align(s.Start), s.Overflow(s.ScrollX), s.Gap(12), s.Padding(0, 0, 8),
	).Children(func() {
		for i := range items {
			a.continueCard(items[i])
		}
	})
}

// continueCard is a compact landscape card in the Continue Watching
// strip. Episode thumbnails and movie backdrops are both 16:9 artwork;
// the poster is the fallback when an item has no landscape image.
func (a *App) continueCard(item client.MediaItem) {
	art := item.Backdrop()
	if art == "" {
		art = item.Poster()
	}
	dur := 0
	if item.Duration != nil {
		dur = *item.Duration
	}
	ui.ButtonBase().Label("Continue "+item.Title).
		Style(
			s.Width(func() s.Length {
				if a.compact() {
					return 168
				}
				return 208
			}),
			s.MinHeight(44), s.NoShrink(true), s.Direction(s.Vertical), s.Align(s.Start),
			s.Justify(s.Start), s.Gap(7), s.Padding(0), s.SnapAlign(s.Start),
		).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.AspectRatio(16.0/9.0), posterBox, s.Overflow(s.Clip),
		).Children(func() {
			a.continueArtwork(art)
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(4),
				s.Background(s.RGBA(255, 255, 255, 0.28)),
			).Children(func() {
				ui.Box().Style(
					s.Height(4), s.Background(s.Palette.Accent),
					s.Width(s.Percent(float32(progressPercent(item.Position, dur)))),
				)
			})
		})
		title := item.Title
		if item.Type == "episode" && item.ShowTitle != "" {
			title = item.ShowTitle
		}
		ui.Text(title).Style(s.FontWeight(s.Bold), s.MaxLines(1))
		if line := a.continueMeta(item, dur); line != "" {
			ui.Text(line).Style(smallMuted, s.MaxLines(1))
		}
	}).OnClick(func() { a.router.Push("/play/" + item.ID) })
}

// continueArtwork fills the card's 16:9 frame, cropping as the web's
// background-size: cover does.
func (a *App) continueArtwork(url string) {
	sig := a.posterSignal(url, 480)
	ui.Box().Style(s.Position(s.Absolute), s.Size(s.Fill)).PassThrough(true).Children(func() {
		ui.Dynamic(func() {
			if bmp := sig.Get(); bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill)).PassThrough(true)
			}
		})
	})
}

// continueMeta is the secondary line under a Continue Watching title:
// episode number, episode title and remaining time, or movie year and
// remaining time.
func (a *App) continueMeta(item client.MediaItem, dur int) string {
	parts := make([]string, 0, 3)
	if item.Type == "episode" {
		if code := episodeCode(item.Season, item.Episode); code != "" {
			parts = append(parts, code)
		}
		if item.ShowTitle != "" {
			parts = append(parts, item.Title)
		}
	} else if y := yearText(&item); y != "" {
		parts = append(parts, y)
	}
	if left := a.continueRemaining(item.Position, dur); left != "" {
		parts = append(parts, left)
	}
	return joinMeta(parts)
}

func episodeCode(season, episode *int) string {
	switch {
	case season != nil && episode != nil:
		return fmt.Sprintf("S%02d E%02d", *season, *episode)
	case season != nil:
		return fmt.Sprintf("S%02d", *season)
	case episode != nil:
		return fmt.Sprintf("E%02d", *episode)
	}
	return ""
}

// continueRemaining renders the time left at whole-minute precision.
// Continue Watching durations are seconds (see client.ContinueWatching),
// unlike the catalog runtime in minutes used elsewhere.
func (a *App) continueRemaining(pos, dur int) string {
	if dur <= 0 {
		return ""
	}
	left := max(dur-pos, 0)
	if left < 60 {
		return a.T("dashboard.remaining", "time", a.T("dashboard.lessThanMinute"))
	}
	minutes := (left + 59) / 60
	if minutes < 60 {
		return a.T("dashboard.remaining", "time", a.T("dashboard.minutesShort", "count", minutes))
	}
	return a.T("dashboard.remaining", "time", clock(left))
}

func joinMeta(parts []string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += " · "
		}
		out += p
	}
	return out
}
