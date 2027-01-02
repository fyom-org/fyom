package desktopui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// detailBundle is everything a detail or player page needs, fetched
// in one async unit.
type detailBundle struct {
	item    *client.MediaItem
	prog    *client.Progress
	players []client.ExternalPlayer
	eps     []client.MediaItem
	cont    []client.MediaItem
}

// episodeSeason/episodeNumber read the optional season/episode
// numbers (nil sorts as 0, i.e. specials first), matching the
// server's ORDER BY season, episode.
func episodeSeason(m client.MediaItem) int {
	if m.Season == nil {
		return 0
	}
	return *m.Season
}

func episodeNumber(m client.MediaItem) int {
	if m.Episode == nil {
		return 0
	}
	return *m.Episode
}

func sortEpisodesByNumber(eps []client.MediaItem) []client.MediaItem {
	sorted := make([]client.MediaItem, len(eps))
	copy(sorted, eps)
	slices.SortFunc(sorted, func(x, y client.MediaItem) int {
		if episodeSeason(x) != episodeSeason(y) {
			return episodeSeason(x) - episodeSeason(y)
		}
		return episodeNumber(x) - episodeNumber(y)
	})
	return sorted
}

// resolveShowPlayTarget picks the episode to play from a series
// detail page: the newest in-progress episode for the show, else
// the next episode after the last watched one, else S1E1 (first
// regular-season episode; specials only when no regular episode
// exists). Returns "" when the show has no episodes.
func resolveShowPlayTarget(showID string, eps, cont []client.MediaItem) string {
	if len(eps) == 0 {
		return ""
	}
	sorted := sortEpisodesByNumber(eps)
	inShow := make(map[string]bool, len(sorted))
	for _, ep := range sorted {
		inShow[ep.ID] = true
	}
	for _, c := range cont {
		if c.ShowID == showID && inShow[c.ID] {
			return c.ID
		}
	}
	for i := len(sorted) - 1; i >= 0; i-- {
		if sorted[i].UserStatus == "watched" {
			if i+1 < len(sorted) {
				return sorted[i+1].ID
			}
			break
		}
	}
	for _, ep := range sorted {
		if episodeSeason(ep) >= 1 {
			return ep.ID
		}
	}
	return sorted[0].ID
}

func (a *App) fetchBundle(ctx context.Context, id string) (*detailBundle, error) {
	item, err := a.api.MediaDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	b := &detailBundle{item: item, prog: &client.Progress{}}
	if p, err := a.api.GetProgress(ctx, id); err == nil && p != nil {
		b.prog = p
	}
	// A phone is a client: the external players live on the server's
	// machine, where this app has no say. The player offers the stream
	// address instead.
	if !a.phone() {
		if players, err := a.api.ExternalPlayers(ctx); err == nil {
			b.players = players
		}
	}
	if item.Type == "show" {
		if eps, err := a.api.Episodes(ctx, id); err == nil {
			b.eps = eps
		}
		if cont, err := a.api.ContinueWatchingForShow(ctx, id); err == nil {
			b.cont = cont
		}
	}
	return b, nil
}

// markStatusValues are the statuses a viewer can set, matching the web
// detail page. Clearing a status is a separate action, not a fifth mark.
var markStatusValues = []string{"want_to_watch", "watching", "watched", "dropped"}

func markStatusIndex(status string) int {
	for i, v := range markStatusValues {
		if v == status {
			return i
		}
	}
	return -1
}

func hasMarkedStatus(status string) bool {
	return markStatusIndex(status) >= 0
}

func (a *App) detailPage(id string) {
	bundle := ui.NewAsync(func() string { return id }, func(ctx context.Context, key string) (*detailBundle, error) {
		return a.fetchBundle(ctx, key)
	})
	// No page padding: the hero bleeds to the content edges and the
	// body column carries its own padding (see detailBody).
	expandedSeasons := ui.NewSignalFunc(map[int]bool{}, nil)
	ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
		ui.Dynamic(func() {
			if b := bundle.Get(); b != nil && b.item != nil {
				a.detailBackdrop(b)
			}
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Errored(a.errorBox(), func() {
				ui.Loading(a.loadingBox(), func() {
					ui.Dynamic(func() {
						a.detailBody(bundle.Get(), expandedSeasons)
					})
				})
			})
		})
	})
}

// detailBackdrop paints the fixed full-page backdrop behind the detail
// content, as the web page's fixed .backdrop does, with its bottom
// progress bar while the item is in progress.
func (a *App) detailBackdrop(b *detailBundle) {
	a.backdropLayers(b.item.Backdrop())
	if b.prog == nil || b.prog.Position <= 0 || b.prog.Duration <= 0 || b.prog.Finished {
		return
	}
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(4),
		s.Background(s.RGBA(255, 255, 255, 0.28))).PassThrough(true).Children(func() {
		ui.Box().Style(s.Height(4), s.Width(s.Percent(float32(progressPercent(b.prog.Position, b.prog.Duration)))),
			ui.GradientFill(backdropProgressGradient)).PassThrough(true)
	})
}

func (a *App) detailBody(b *detailBundle, expandedSeasons *ui.Signal[map[int]bool]) {
	if b == nil || b.item == nil {
		ui.Text(func() string { return a.T("common.loading") }).Style(muted)
		return
	}
	item := b.item
	statusNow := ui.NewSignal(item.UserStatus)
	statusIx := ui.NewSignal(markStatusIndex(item.UserStatus))
	versionID := ui.NewSignal(defaultVersionID(item))
	playBusy := ui.NewSignal(false)

	playExternal := func() {
		if playBusy.Peek() {
			return
		}
		target := item.ID
		if item.Type == "show" {
			target = resolveShowPlayTarget(item.ID, b.eps, b.cont)
			if target == "" {
				a.toast(a.T("detail.noEpisodes"))
				return
			}
		} else if v := versionID.Peek(); v != "" {
			target = v
		}
		playBusy.Set(true)
		a.mutate(func() error {
			return a.externalPlay(context.Background(), target)
		}, func(err error) {
			playBusy.Set(false)
			if err != nil {
				a.toast(a.errText(err))
				return
			}
			a.toast(a.T("common.saved"))
		})
	}

	playInternal := func() {
		if item.Type == "show" {
			target := resolveShowPlayTarget(item.ID, b.eps, b.cont)
			if target == "" {
				a.toast(a.T("detail.noEpisodes"))
				return
			}
			a.router.Push("/play/" + target)
			return
		}
		target := item.ID
		if v := versionID.Peek(); v != "" {
			target = v
		}
		a.router.Push("/play/" + target)
	}
	a.detailHero(item, playBusy, playInternal, playExternal)

	ui.Column().Style(s.Gap(16), s.Width(s.Fill), s.AlignSelf(s.Center), s.MaxWidth(980), s.Padding(func() s.Edges {
		if a.tv {
			return s.Pad(tvEdgeY, tvEdgeX)
		}
		if a.compact() {
			return s.Pad(18, 16)
		}
		return s.Pad(24, 28)
	})).Children(func() {
		var facts []string
		if len(item.Genres) != 0 {
			facts = append(facts, strings.Join(item.Genres, ", "))
		}
		if len(item.Studios) != 0 {
			facts = append(facts, strings.Join(item.Studios, ", "))
		}
		if len(facts) != 0 {
			ui.Text(strings.Join(facts, " · ")).Style(muted)
		}
		if strings.TrimSpace(item.Overview) != "" {
			ui.Text(item.Overview).Style(s.FontSize(14))
		} else {
			ui.Text(func() string { return a.T("detail.noOverview") }).Style(muted)
		}
		if b.prog != nil && b.prog.Position != 0 {
			a.progressBar(b.prog.Position, b.prog.Duration)
		}
		if len(item.Versions) != 0 && len(item.Versions) != 1 {
			ids := make([]string, 0, len(item.Versions))
			for _, v := range item.Versions {
				ids = append(ids, v.ID)
			}
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return a.T("detail.version") }).Style(fieldLbl)
				a.selectNamed(versionID, ids, func(v string) string {
					for _, ver := range item.Versions {
						if ver.ID == v {
							return ver.Label
						}
					}
					return v
				}).Label("Version").Style(tapTarget())
			})
		}
		foundPlayers := []string{}
		for _, p := range b.players {
			if p.Found {
				foundPlayers = append(foundPlayers, p.Label())
			}
		}
		if len(foundPlayers) != 0 {
			ui.Text(strings.Join(foundPlayers, " · ")).Style(smallMuted)
		}
		if u := a.user.Peek(); u != nil && u.IsGuest() {
			ui.Text(func() string { return a.T("profile.guestNote") }).Style(muted)
		} else {
			statusLabel := func() string {
				if hasMarkedStatus(statusNow.Get()) {
					return a.T("detail.status")
				}
				return a.T("detail.markAs")
			}
			labels := make([]string, 0, len(markStatusValues))
			for _, v := range markStatusValues {
				labels = append(labels, a.T("status."+v))
			}
			statusStr := ui.NewSignal(item.UserStatus)
			if !hasMarkedStatus(statusStr.Peek()) {
				statusStr.Set("")
			}
			ui.Watch(statusIx.Get, func(ix, _ int) {
				if ix >= 0 && ix < len(markStatusValues) && statusStr.Peek() != markStatusValues[ix] {
					statusStr.Set(markStatusValues[ix])
				}
				if ix < 0 && statusStr.Peek() != "" {
					statusStr.Set("")
				}
			})
			ui.Watch(statusStr.Get, func(v, _ string) {
				if ix := markStatusIndex(v); ix != statusIx.Peek() {
					statusIx.Set(ix)
				}
			})
			saveStatus := func(want string) {
				current := statusNow.Peek()
				if want == current || (want == "none" && !hasMarkedStatus(current)) {
					return
				}
				a.mutate(func() error {
					return a.api.SetStatus(context.Background(), item.ID, want)
				}, func(err error) {
					if err != nil {
						a.toast(a.errText(err))
						statusIx.Set(markStatusIndex(statusNow.Peek()))
						return
					}
					item.UserStatus = want
					statusNow.Set(want)
					statusIx.Set(markStatusIndex(want))
					a.toast(a.T("common.saved"))
				})
			}
			clearBtn := func() {
				ui.Show(func() bool { return hasMarkedStatus(statusNow.Get()) }, func() {
					ui.Button(func() string { return a.T("detail.clear") }).Label("Clear").
						Style(tapTarget()).OnClick(func() { saveStatus("none") })
				})
			}
			statusSelect := func() ui.Element {
				return a.selectNamed(statusStr, markStatusValues, func(v string) string {
					if v == "" {
						return a.T("detail.markAs")
					}
					return a.T("status." + v)
				}).Label("Status").Style(tapTarget())
			}
			// Segments follow the arrows, so a remote passing over them
			// would change the status: a television picks from a list.
			ui.Show(a.compact, func() {
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text(statusLabel).Style(fieldLbl)
					ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
						statusSelect()
						clearBtn()
					})
				})
			}, func() {
				ui.Show(func() bool { return a.tv }, func() {
					ui.Text(statusLabel).Style(fieldLbl)
					statusSelect()
					clearBtn()
				}, func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Text(statusLabel).Style(fieldLbl)
						ui.Segmented(statusIx, labels...).Label("Status")
						clearBtn()
					})
				})
			})
			ui.Watch(statusIx.Get, func(ix, _ int) {
				if ix == markStatusIndex(statusNow.Peek()) {
					return
				}
				if ix < 0 || ix >= len(markStatusValues) {
					return
				}
				saveStatus(markStatusValues[ix])
			})
		}
		if item.Type == "show" {
			a.episodeList(b.eps, expandedSeasons)
		}
		if a.showCast.Get() && len(item.Actors) != 0 {
			ui.Text(func() string { return a.T("detail.cast") }).Style(sectionStyle)
			castRow := s.Of(s.Gap(16), s.Wrap(true))
			if a.tv {
				castRow = s.Of(s.Gap(16), s.Overflow(s.ScrollX), s.Wrap(false), s.Padding(8, 4, 12))
			}
			ui.Row().Style(castRow).Children(func() {
				for i := range item.Actors {
					actor := item.Actors[i]
					ui.Column().Style(s.Gap(4), s.Width(96), s.NoShrink(true)).Children(func() {
						a.posterView(actor.Thumb, 160, 72, 72)
						ui.Text(actor.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.MaxLines(2))
						if actor.Role != "" {
							ui.Text(actor.Role).Style(smallMuted)
						}
					})
				}
			})
		}
	})
}

// detailHero is the banner at the top of the detail page, over the
// page-wide backdrop (detailBackdrop): the poster, title logo (or
// image, when loaded), tagline, facts, and playback actions anchored
// to its bottom edge — the native counterpart of the web's hero.
func (a *App) detailHero(item *client.MediaItem, playBusy *ui.Signal[bool], onPlay, onExternal func()) {
	ui.Box().Style(s.Width(s.Fill), s.Height(func() s.Length {
		if a.compact() {
			return 360
		}
		if a.tv {
			return 360 // leaves the overview in view under it
		}
		return 430
	}), s.Overflow(s.Clip)).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Padding(func() s.Edges {
			if a.tv {
				return s.Pad(tvEdgeY, tvEdgeX)
			}
			if a.compact() {
				return s.Pad(16)
			}
			return s.Pad(24, 28)
		})).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(980-56), s.Gap(func() float32 {
				if a.compact() {
					return 14
				}
				return 28
			}), s.Align(s.End)).Children(func() {
				if item.Poster() != "" {
					a.posterViewFn(item.Poster(), 480, func() s.Length {
						if a.compact() {
							return 96
						}
						return 150
					}, func() s.Length {
						if a.compact() {
							return 144
						}
						return 225
					})
				}
				ui.Column().Style(s.Gap(10), s.Grow(1), s.MinWidth(0)).Children(func() {
					a.logoView(item.Logo(), item.Title)
					if item.Tagline != "" {
						ui.Text(item.Tagline).Style(s.Of(s.FontSize(14), s.Italic(true), s.TextColor(s.Palette.Accent)))
					}
					var facts []string
					if line := a.metaLine(item); line != "" {
						facts = append(facts, line)
					}
					if item.MPAA != "" {
						facts = append(facts, item.MPAA)
					}
					if item.Rating != nil {
						facts = append(facts, fmt.Sprintf("★ %.1f", *item.Rating))
					}
					if item.UserRating != nil {
						facts = append(facts, fmt.Sprintf("☆ %.1f", *item.UserRating))
					}
					if item.Type == "episode" && item.Aired != "" {
						facts = append(facts, item.Aired)
					}
					if len(facts) != 0 {
						ui.Text(strings.Join(facts, " · ")).Style(muted)
					}
					ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
						play := ui.PrimaryButton(func() string { return a.T("player.play") }).Label("Play").
							Style(tapTarget()).OnClick(onPlay)
						if a.tv {
							play.AutoFocus()
						}
						// A phone cannot reach the server's players; it
						// hands the stream address to another app instead
						// (see the player page).
						if !a.phone() {
							ui.Button(func() string {
								if playBusy.Get() {
									return a.T("detail.playing")
								}
								return a.T("detail.playExternal")
							}).Label("Play with external player").Style(tapTarget()).Disabled(playBusy.Get).OnClick(onExternal)
						}
					})
				})
			})
		})
	})
}

func defaultVersionID(item *client.MediaItem) string {
	for _, v := range item.Versions {
		if v.IsDefault {
			return v.ID
		}
	}
	if len(item.Versions) != 0 {
		return item.Versions[0].ID
	}
	return item.ID
}

func isAbsoluteURL(u string) bool {
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

type seasonGroup struct {
	season   int
	episodes []client.MediaItem
}

func groupEpisodesBySeason(eps []client.MediaItem) []seasonGroup {
	sorted := sortEpisodesByNumber(eps)
	groups := make([]seasonGroup, 0)
	for _, ep := range sorted {
		season := episodeSeason(ep)
		if n := len(groups); n == 0 || groups[n-1].season != season {
			groups = append(groups, seasonGroup{season: season})
		}
		groups[len(groups)-1].episodes = append(groups[len(groups)-1].episodes, ep)
	}
	return groups
}

func (a *App) seasonTitle(season int) string {
	if season == 0 {
		return a.T("detail.specials")
	}
	return a.T("detail.season", "n", season)
}

func (a *App) seasonExpanded(season int, expanded *ui.Signal[map[int]bool]) bool {
	if expanded != nil {
		if v, ok := expanded.Get()[season]; ok {
			return v
		}
	}
	return a.seasonsExpanded.Get()
}

func (a *App) toggleSeason(season int, expanded *ui.Signal[map[int]bool]) {
	next := map[int]bool{}
	for k, v := range expanded.Peek() {
		next[k] = v
	}
	next[season] = !a.seasonExpanded(season, expanded)
	expanded.Set(next)
}

func (a *App) episodeList(eps []client.MediaItem, expanded *ui.Signal[map[int]bool]) {
	ui.Text(func() string { return a.T("detail.episodes") }).Style(sectionStyle)
	if len(eps) == 0 {
		ui.Text(func() string { return a.T("detail.noEpisodes") }).Style(muted)
		return
	}
	for _, group := range groupEpisodesBySeason(eps) {
		g := group
		title := a.seasonTitle(g.season)
		ui.Button(func() string {
			mark := "▸"
			if a.seasonExpanded(g.season, expanded) {
				mark = "▾"
			}
			return mark + "  " + a.seasonTitle(g.season) + "  ·  " + a.T("detail.episodeCount", "count", len(g.episodes))
		}).Label("Toggle "+title).Style(s.Width(s.Fill), tapTarget()).OnClick(func() {
			a.toggleSeason(g.season, expanded)
		})
		ui.Show(func() bool { return a.seasonExpanded(g.season, expanded) }, func() {
			if a.tv {
				a.tvEpisodes(g.episodes)
				return
			}
			for i := range g.episodes {
				a.episodeRow(g.episodes[i])
			}
		})
	}
}

func (a *App) episodeRow(ep client.MediaItem) {
	label := "Play " + ep.Title
	ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Padding(6, 0)).Children(func() {
		a.posterView(ep.Poster(), 240, 54, 80)
		ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(0)).Children(func() {
			title := ep.Title
			if ep.Season != nil && ep.Episode != nil {
				title = fmt.Sprintf("S%d E%d · %s", *ep.Season, *ep.Episode, title)
			}
			ui.Text(title).Style(s.FontWeight(s.Bold), s.MaxLines(1))
			ui.Text(a.metaLine(&ep)).Style(smallMuted)
		})
		ui.Button(func() string { return a.T("player.play") }).Label(label).
			Style(tapTarget()).OnClick(func() { a.openMedia(ep.ID) })
	})
}
