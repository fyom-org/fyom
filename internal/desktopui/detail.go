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
		if cont, err := a.api.ContinueWatching(ctx); err == nil {
			b.cont = cont
		}
	}
	return b, nil
}

var statusValues = []string{"none", "want_to_watch", "watching", "watched", "dropped"}

func statusIndex(status string) int {
	for i, v := range statusValues {
		if v == status {
			return i
		}
	}
	return 0
}

func (a *App) detailPage(id string) {
	bundle := ui.NewAsync(func() string { return id }, func(ctx context.Context, key string) (*detailBundle, error) {
		return a.fetchBundle(ctx, key)
	})
	// No page padding: the hero bleeds to the content edges and the
	// body column carries its own padding (see detailBody).
	ui.ScrollView().Style(s.Grow(1)).Children(func() {
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					a.detailBody(bundle.Get())
				})
			})
		})
	})
}

func (a *App) detailBody(b *detailBundle) {
	if b == nil || b.item == nil {
		ui.Text(func() string { return a.T("common.loading") }).Style(muted)
		return
	}
	item := b.item
	isGuest := false
	if u := a.user.Peek(); u != nil && u.IsGuest() {
		isGuest = true
	}
	statusIx := ui.NewSignal(statusIndex(item.UserStatus))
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
			_, err := a.api.ExternalPlay(context.Background(), target, "")
			return err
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
	var markPlayed func()
	if !isGuest && item.Type != "show" {
		markPlayed = func() {
			a.mutate(func() error {
				return a.api.MarkPlayed(context.Background(), item.ID)
			}, func(err error) {
				if err != nil {
					a.toast(a.errText(err))
					return
				}
				a.toast(a.T("common.saved"))
			})
		}
	}
	a.detailHero(item, playBusy, playInternal, playExternal, markPlayed)

	ui.Column().Style(s.Gap(16), s.MaxWidth(980), s.Padding(func() s.Edges {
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
				ui.SelectNamed(versionID, ids, func(v string) string {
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
		if isGuest {
			ui.Text(func() string { return a.T("profile.guestNote") }).Style(muted)
		} else {
			ui.Text(func() string { return a.T("detail.status") }).Style(fieldLbl)
			labels := make([]string, 0, len(statusValues))
			for _, v := range statusValues {
				labels = append(labels, a.T("status."+v))
			}
			statusStr := ui.NewSignal(statusValues[statusIndex(item.UserStatus)])
			ui.Watch(statusIx.Get, func(ix, _ int) {
				if ix >= 0 && ix < len(statusValues) && statusStr.Peek() != statusValues[ix] {
					statusStr.Set(statusValues[ix])
				}
			})
			ui.Watch(statusStr.Get, func(v, _ string) {
				if ix := statusIndex(v); ix != statusIx.Peek() {
					statusIx.Set(ix)
				}
			})
			ui.Show(func() bool { return a.compact() }, func() {
				ui.SelectNamed(statusStr, statusValues, func(v string) string {
					return a.T("status." + v)
				}).Label("Status").Style(tapTarget())
			}, func() {
				ui.Segmented(statusIx, labels...).Label("Status")
			})
			ui.Watch(statusIx.Get, func(ix, _ int) {
				if ix == statusIndex(item.UserStatus) {
					return
				}
				var want string
				switch ix {
				case 0, 1, 2, 3, 4:
					want = statusValues[ix]
				default:
					return
				}
				a.mutate(func() error {
					return a.api.SetStatus(context.Background(), item.ID, want)
				}, func(err error) {
					if err != nil {
						a.toast(a.errText(err))
						statusIx.Set(statusIndex(item.UserStatus))
						return
					}
					item.UserStatus = want
					a.toast(a.T("common.saved"))
				})
			})
		}
		if item.Type == "show" {
			a.episodeList(b.eps)
		}
		if len(item.Actors) != 0 {
			ui.Text(func() string { return a.T("detail.cast") }).Style(sectionStyle)
			ui.Row().Style(s.Gap(16), s.Wrap(true)).Children(func() {
				for i := range item.Actors {
					actor := item.Actors[i]
					ui.Column().Style(s.Gap(4), s.Width(96)).Children(func() {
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

// detailHero is the immersive banner at the top of the detail page:
// blurred backdrop fades into the page background (backdropLayers),
// with the poster, title logo (or image, when loaded), tagline,
// facts, and playback actions anchored to its bottom edge — the
// native counterpart of the web's fixed .backdrop hero. onMarkPlayed
// is nil when marking played does not apply (guests, shows).
func (a *App) detailHero(item *client.MediaItem, playBusy *ui.Signal[bool], onPlay, onExternal, onMarkPlayed func()) {
	ui.Box().Style(s.Width(s.Fill), s.Height(func() s.Length {
		if a.compact() {
			return 360
		}
		return 430
	}), s.Background(s.Palette.Background), s.Overflow(s.Clip)).Children(func() {
		a.backdropLayers(item.Backdrop())
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(func() s.Edges {
			if a.compact() {
				return s.Pad(16)
			}
			return s.Pad(24, 28)
		})).Children(func() {
			ui.Row().Style(s.Gap(func() float32 {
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
						ui.PrimaryButton(func() string { return a.T("player.play") }).Label("Play").
							Style(tapTarget()).OnClick(onPlay)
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
						if onMarkPlayed != nil {
							ui.Button(func() string { return a.T("detail.markPlayed") }).Label("Mark played").
								Style(tapTarget()).OnClick(onMarkPlayed)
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

func (a *App) episodeList(eps []client.MediaItem) {
	ui.Text(func() string { return a.T("detail.episodes") }).Style(sectionStyle)
	if len(eps) == 0 {
		ui.Text(func() string { return a.T("detail.noEpisodes") }).Style(muted)
		return
	}
	for i := range eps {
		ep := eps[i]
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
				dur := 0
				if ep.Duration != nil {
					dur = *ep.Duration * 60
				}
				_ = dur
			})
			ui.Button(func() string { return a.T("player.play") }).Label(label).
				Style(tapTarget()).OnClick(func() { a.openMedia(ep.ID) })
		})
	}
}
