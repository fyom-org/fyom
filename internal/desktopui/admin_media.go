package desktopui

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type adminMediaBundle struct {
	libs []client.AdminLibrary
	list *client.AdminMediaList
}

func (a *App) adminMediaPage() {
	query := ui.NewSignal("")
	appliedQuery := ui.NewSignal("")
	typ := ui.NewSignal("")
	libSel := ui.NewSignal("")
	page := ui.NewSignal(1)
	refreshIx := ui.NewSignal(0)
	expanded := ui.NewSignalFunc(map[string]bool{}, nil)
	confirmOpen := ui.NewSignal(false)
	confirmText := ui.NewSignal("")
	var confirmAction func()

	ctx := ui.Current()
	var cancel func()
	ui.Watch(query.Get, func(_, _ string) {
		if cancel != nil {
			cancel()
		}
		cancel = ctx.After(350*time.Millisecond, func() {
			appliedQuery.Set(query.Peek())
			page.Set(1)
		})
	})

	bundle := ui.NewAsync(func() string {
		return fmt.Sprintf("%s\x1f%s\x1f%s\x1f%d\x1f%d", appliedQuery.Get(), typ.Get(), libSel.Get(), page.Get(), refreshIx.Get())
	}, func(ctx context.Context, key string) (*adminMediaBundle, error) {
		parts := strings.Split(key, "\x1f")
		libs, err := a.api.AdminLibraries(ctx)
		if err != nil {
			return nil, err
		}
		pg := 1
		_, _ = fmt.Sscan(parts[3], &pg)
		list, err := a.api.AdminMedia(ctx, client.AdminMediaParams{
			Query: parts[0], Type: parts[1], LibraryID: parts[2], Page: pg, Limit: 30,
		})
		if err != nil {
			return nil, err
		}
		return &adminMediaBundle{libs: libs, list: list}, nil
	})

	askDelete := func(item client.AdminMediaItem) {
		confirmText.Set(a.T("admin.confirmDeleteNamed", "name", item.Title))
		confirmAction = func() {
			a.mutate(func() error {
				return a.api.AdminDeleteMedia(context.Background(), item.ID)
			}, func(err error) {
				if err != nil {
					a.toast(a.errText(err))
					return
				}
				refreshIx.Set(refreshIx.Peek() + 1)
			})
		}
		confirmOpen.Set(true)
	}

	ui.Column().Style(s.Grow(1), s.Padding(20, 28), s.Gap(12), s.MinWidth(0)).Children(func() {
		a.centeredColumn(12).Style(s.Grow(1)).Children(func() {
			ui.Text(func() string { return a.T("admin.media") }).Style(titleStyle)
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.SearchField(query).Placeholder(func() string { return a.T("admin.media.search") }).Label("Search media").Style(s.Width(260))
				a.selectNamed(typ, []string{"", "movie", "show", "episode"}, func(v string) string {
					switch v {
					case "movie":
						return a.T("library.typeMovie")
					case "show":
						return a.T("library.typeShow")
					case "episode":
						return a.T("detail.episodes")
					}
					return a.T("common.all")
				}).Label("Type filter")
			})
			ui.Errored(a.errorBox(), func() {
				ui.Loading(a.loadingBox(), func() {
					ui.Dynamic(func() {
						b := bundle.Get()
						if b == nil || b.list == nil {
							return
						}
						libName := map[string]string{}
						for _, l := range b.libs {
							libName[l.ID] = l.Name
						}
						options := []string{""}
						for _, l := range b.libs {
							options = append(options, l.ID)
						}
						a.selectNamed(libSel, options, func(v string) string {
							if v == "" {
								return a.T("common.all")
							}
							return libName[v]
						}).Label("Library filter")
						if len(b.list.Items) == 0 {
							ui.Text(func() string { return a.T("admin.media.empty") }).Style(muted)
							return
						}
						ui.ScrollView().Style(s.Grow(1)).Children(func() {
							for i := range b.list.Items {
								item := b.list.Items[i]
								a.adminMediaRow(item, libName[item.LibraryID], expanded, askDelete)
							}
						})
						ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
							ui.Button(func() string { return a.T("admin.media.prevPage") }).Label("Previous page").
								Disabled(func() bool { return page.Get() == 1 }).
								OnClick(func() { page.Set(page.Peek() - 1) })
							ui.Text(a.T("admin.media.pageInfo", "page", b.list.Page, "pages", max(b.list.TotalPages, 1))).Style(smallMuted)
							ui.Button(func() string { return a.T("admin.media.nextPage") }).Label("Next page").
								Disabled(func() bool { return min(page.Get(), b.list.TotalPages) == b.list.TotalPages }).
								OnClick(func() { page.Set(page.Peek() + 1) })
						})
					})
				})
			})
		})
	})
	a.confirmDialogInto(confirmOpen, confirmText, func() {
		if confirmAction != nil {
			confirmAction()
		}
	})
}

func (a *App) adminMediaRow(item client.AdminMediaItem, libName string, expanded *ui.Signal[map[string]bool], askDelete func(client.AdminMediaItem)) {
	title := item.Title
	if item.ParentTitle != "" {
		title = item.ParentTitle + " · " + title
	}
	meta := item.Type
	if item.Year != 0 {
		meta += " · " + fmt.Sprint(item.Year)
	}
	if item.Status == "missing" {
		meta += " · " + a.T("admin.missing")
	}
	if libName != "" {
		meta += " · " + libName
	}
	ui.Column().Style(s.Gap(4), s.Padding(6, 0)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Bold), s.MaxLines(1))
				ui.Text(meta).Style(smallMuted)
			})
			if item.Type == "show" && len(item.Episodes) != 0 {
				ui.Text(a.T("admin.media.episodes", "count", len(item.Episodes))).Style(smallMuted)
				ui.Button("+").Label("Toggle episodes " + item.Title).OnClick(func() {
					next := map[string]bool{}
					for k, v := range expanded.Peek() {
						next[k] = v
					}
					next[item.ID] = !next[item.ID]
					expanded.Set(next)
				})
			}
			ui.Button(func() string { return a.T("admin.delete") }).Label("Delete " + item.Title).
				OnClick(func() { askDelete(item) })
		})
		ui.Dynamic(func() {
			if !expanded.Get()[item.ID] {
				return
			}
			for i := range item.Episodes {
				ep := item.Episodes[i]
				epTitle := ep.Title
				if ep.Season != nil && ep.Episode != nil {
					epTitle = fmt.Sprintf("S%d E%d · %s", *ep.Season, *ep.Episode, epTitle)
				}
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(2, 0, 2, 28)).Children(func() {
					ui.Text(epTitle).Style(s.Grow(1), s.MaxLines(1))
					ui.Button(func() string { return a.T("admin.delete") }).Label("Delete " + epTitle).
						OnClick(func() { askDelete(ep) })
				})
			}
		})
	})
}
