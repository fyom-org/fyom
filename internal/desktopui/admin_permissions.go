package desktopui

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type permUser struct {
	id, username, role string
}

func privileged(role string) bool {
	return role == "admin" || role == "owner"
}

func (a *App) adminPermissionsPage() {
	refreshIx := ui.NewSignal(0)
	entries := ui.NewAsync(func() int { return refreshIx.Get() }, func(ctx context.Context, _ int) ([]client.PermissionEntry, error) {
		return a.api.AdminPermissions(ctx)
	})
	ui.ScrollView().Style(a.pagePad()).Children(func() {
		ui.Text(func() string { return a.T("admin.permissions") }).Style(titleStyle)
		a.adminReadOnlyNotice()
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					a.permissionsMatrix(entries.Get())
				})
			})
		})
	})
}

func (a *App) permissionsMatrix(rows []client.PermissionEntry) {
	users := []permUser{}
	libs := []client.AdminLibrary{}
	seenUser := map[string]bool{}
	seenLib := map[string]bool{}
	cells := map[string]*ui.Signal[bool]{}
	lastByKey := map[string]bool{}
	for _, r := range rows {
		if !seenUser[r.UserID] {
			seenUser[r.UserID] = true
			users = append(users, permUser{id: r.UserID, username: r.Username, role: r.Role})
		}
		if !seenLib[r.LibraryID] {
			seenLib[r.LibraryID] = true
			libs = append(libs, client.AdminLibrary{Library: client.Library{ID: r.LibraryID, Name: r.LibraryName}})
		}
		cells[r.UserID+"\x1f"+r.LibraryID] = ui.NewSignal(r.CanView || privileged(r.Role))
	}

	setAll := func(u permUser, want bool) {
		if a.lan {
			return
		}
		updates := make([]client.PermissionUpdate, 0, len(libs))
		for _, l := range libs {
			updates = append(updates, client.PermissionUpdate{UserID: u.id, LibraryID: l.ID, CanView: want})
		}
		if len(updates) == 0 {
			return
		}
		a.mutate(func() error {
			return a.api.AdminSetPermissionsBatch(context.Background(), updates)
		}, func(err error) {
			if err != nil {
				a.toast(a.errText(err))
				return
			}
			for _, l := range libs {
				key := u.id + "\x1f" + l.ID
				if sig := cells[key]; sig != nil {
					lastByKey[key] = want
					sig.Set(want)
				}
			}
			a.toast(a.T("common.saved"))
		})
	}

	for _, u := range users {
		user := u
		isPriv := privileged(user.role)
		ui.Column().Style(statCard, s.Gap(8), s.MinWidth(420)).Children(func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Disabled(a.lan).Children(func() {
				ui.Column().Style(s.Gap(2), s.MinWidth(160)).Children(func() {
					ui.Text(user.username).Style(s.FontWeight(s.Bold), s.FontSize(15))
					ui.Text(user.role).Style(smallMuted)
				})
				ui.Text(func() string {
					granted := len(libs)
					if !isPriv {
						granted = 0
						for _, l := range libs {
							if sig := cells[user.id+"\x1f"+l.ID]; sig != nil && sig.Get() {
								granted++
							}
						}
					}
					return a.T("admin.permissions.accessible", "granted", granted, "total", len(libs))
				}).Style(smallMuted)
				if !isPriv {
					ui.Button(func() string { return a.T("admin.permissions.grantAll") }).Label("Grant all " + user.username).
						OnClick(func() { setAll(user, true) })
					ui.Button(func() string { return a.T("admin.permissions.revokeAll") }).Label("Revoke all " + user.username).
						OnClick(func() { setAll(user, false) })
				}
			})
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Disabled(a.lan).Children(func() {
				for _, l := range libs {
					lib := l
					sig := cells[user.id+"\x1f"+lib.ID]
					if sig == nil {
						continue
					}
					key := user.id + "\x1f" + lib.ID
					if _, seen := lastByKey[key]; !seen {
						lastByKey[key] = sig.Peek()
					}
					ui.Watch(sig.Get, func(v, _ bool) {
						if a.lan || v == lastByKey[key] {
							return
						}
						prev := lastByKey[key]
						lastByKey[key] = v
						a.mutate(func() error {
							return a.api.AdminSetPermission(context.Background(), user.id, lib.ID, v)
						}, func(err error) {
							if err != nil {
								a.toast(a.errText(err))
								lastByKey[key] = prev
								sig.Set(prev)
							}
						})
					})
					cb := ui.Checkbox(sig, lib.Name)
					if isPriv {
						cb.Disabled(true)
					}
				}
			})
		})
	}
}
