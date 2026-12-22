package desktopui

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type adminUserFormState struct {
	username   *ui.Signal[string]
	password   *ui.Signal[string]
	role       *ui.Signal[string]
	disabled   *ui.Signal[bool]
	editingID  *ui.Signal[string]
	errText    *ui.Signal[string]
	busy       *ui.Signal[bool]
	resetPass  *ui.Signal[string]
	resetError *ui.Signal[string]
}

func newAdminUserFormState() *adminUserFormState {
	return &adminUserFormState{
		username:   ui.NewSignal(""),
		password:   ui.NewSignal(""),
		role:       ui.NewSignal("user"),
		disabled:   ui.NewSignal(false),
		editingID:  ui.NewSignal(""),
		errText:    ui.NewSignal(""),
		busy:       ui.NewSignal(false),
		resetPass:  ui.NewSignal(""),
		resetError: ui.NewSignal(""),
	}
}

func (st *adminUserFormState) reset() {
	st.username.Set("")
	st.password.Set("")
	st.role.Set("user")
	st.disabled.Set(false)
	st.editingID.Set("")
	st.errText.Set("")
	st.busy.Set(false)
	st.resetPass.Set("")
	st.resetError.Set("")
}

func (st *adminUserFormState) edit(u client.AdminUser) {
	st.editingID.Set(u.ID)
	st.username.Set(u.Username)
	st.password.Set("")
	st.role.Set(u.Role)
	st.disabled.Set(u.Disabled)
	st.errText.Set("")
	st.resetPass.Set("")
	st.resetError.Set("")
}

func adminUserNameValid(username string) bool {
	username = strings.TrimSpace(username)
	n := utf8.RuneCountInString(username)
	if n < 3 || n > 64 {
		return false
	}
	if strings.EqualFold(username, "guest") {
		return false
	}
	if strings.IndexFunc(username, unicode.IsControl) >= 0 {
		return false
	}
	return strings.TrimSpace(username) == username
}

func adminUserPasswordValid(password string) bool {
	n := len(password)
	return n >= 8 && n <= 72
}

func (a *App) adminUsersPage() {
	refreshIx := ui.NewSignal(0)
	form := newAdminUserFormState()
	resetOpen := ui.NewSignal(false)
	var resetTarget *client.AdminUser
	deleteOpen := ui.NewSignal(false)
	deleteText := ui.NewSignal("")
	var deleteTarget *client.AdminUser

	users := ui.NewAsync(func() int { return refreshIx.Get() }, func(ctx context.Context, _ int) ([]client.AdminUser, error) {
		return a.api.AdminUsers(ctx)
	})

	openReset := func(u client.AdminUser) {
		form.resetPass.Set("")
		form.resetError.Set("")
		resetTarget = &u
		resetOpen.Set(true)
	}
	openDelete := func(u client.AdminUser) {
		deleteTarget = &u
		deleteText.Set(a.T("admin.confirmDeleteNamed", "name", u.Username))
		deleteOpen.Set(true)
	}

	ui.ScrollView().Style(a.pagePad()).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return !a.compact() }, func() {
				ui.Text(func() string { return a.T("admin.users") }).Style(titleStyle)
			})
			ui.Spacer()
			ui.Button(func() string { return a.T("admin.system.refresh") }).Label("Refresh users").
				OnClick(func() { refreshIx.Set(refreshIx.Peek() + 1) })
		})
		a.adminReadOnlyNotice()
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					list := users.Get()
					ui.Show(func() bool { return !a.lan }, func() {
						a.adminUserForms(form, refreshIx)
					})
					ui.Text(func() string {
						accounts := 0
						admins := 0
						disabled := 0
						for _, u := range list {
							if u.Role == "guest" {
								continue
							}
							accounts++
							if u.Role == "admin" {
								admins++
							}
							if u.Disabled {
								disabled++
							}
						}
						return a.T("admin.users.summary", "accounts", accounts, "admins", admins, "disabled", disabled)
					}).Style(smallMuted)
					if len(list) == 0 {
						ui.Text(func() string { return a.T("admin.users.empty") }).Style(muted)
						return
					}
					for _, u := range list {
						user := u
						a.adminUserRow(user, form, openReset, openDelete)
					}
				})
			})
		})
	})

	ui.Dialog(resetOpen, func(panel ui.Element) {
		panel.Style(s.Padding(20), s.Gap(14), s.Width(func() s.Length {
			if a.compact() {
				return s.Percent(100)
			}
			return 380
		}), s.MaxWidth(s.Percent(100)))
		ui.Text(func() string {
			if resetTarget == nil {
				return a.T("admin.users.reset")
			}
			return a.T("admin.users.resetTitle", "name", resetTarget.Username)
		}).Style(sectionStyle)
		ui.Text(func() string { return a.T("admin.users.newPassword") }).Style(fieldLbl)
		ui.TextInput(form.resetPass).Password(true).Label("Reset user password").
			Placeholder("8-72 characters").Disabled(form.busy.Get)
		ui.Text(form.resetError).Style(errorStyle)
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			ui.Button(func() string { return a.T("common.cancel") }).Label("Cancel password reset").
				Disabled(form.busy.Get).OnClick(func() { resetOpen.Set(false) })
			ui.PrimaryButton(func() string {
				if form.busy.Get() {
					return a.T("common.saving")
				}
				return a.T("admin.users.reset")
			}).Label("Confirm password reset").Disabled(form.busy.Get).OnClick(func() {
				if a.lan || resetTarget == nil || form.busy.Peek() {
					return
				}
				if !adminUserPasswordValid(form.resetPass.Peek()) {
					form.resetError.Set(a.T("admin.users.passwordInvalid"))
					return
				}
				form.resetError.Set("")
				form.busy.Set(true)
				id := resetTarget.ID
				password := form.resetPass.Peek()
				a.mutate(func() error {
					return a.api.AdminResetUserPassword(context.Background(), id, password)
				}, func(err error) {
					form.busy.Set(false)
					if err != nil {
						form.resetError.Set(a.errText(err))
						return
					}
					resetOpen.Set(false)
					form.resetPass.Set("")
					a.toast(a.T("common.saved"))
				})
			})
		})
	})
	a.confirmDialogInto(deleteOpen, deleteText, func() {
		if deleteTarget == nil {
			return
		}
		id := deleteTarget.ID
		a.mutate(func() error {
			return a.api.AdminDeleteUser(context.Background(), id)
		}, func(err error) {
			if err != nil {
				a.toast(a.errText(err))
				return
			}
			if form.editingID.Peek() == id {
				form.reset()
			}
			refreshIx.Set(refreshIx.Peek() + 1)
			a.toast(a.T("common.saved"))
		})
	})
}

func (a *App) adminUserForms(form *adminUserFormState, refreshIx *ui.Signal[int]) {
	ui.Show(func() bool { return form.editingID.Get() == "" }, func() {
		a.adminUserCreateForm(form, refreshIx)
	}, func() {
		a.adminUserEditForm(form, refreshIx)
	})
}

func (a *App) adminUserCreateForm(form *adminUserFormState, refreshIx *ui.Signal[int]) {
	submit := func() {
		if a.lan || form.busy.Peek() {
			return
		}
		username := strings.TrimSpace(form.username.Peek())
		password := form.password.Peek()
		if !adminUserNameValid(username) {
			form.errText.Set(a.T("admin.users.usernameInvalid"))
			return
		}
		if !adminUserPasswordValid(password) {
			form.errText.Set(a.T("admin.users.passwordInvalid"))
			return
		}
		form.errText.Set("")
		form.busy.Set(true)
		role := form.role.Peek()
		a.mutate(func() error {
			_, err := a.api.AdminCreateUser(context.Background(), client.AdminUserCreate{
				Username: username, Password: password, Role: role,
			})
			return err
		}, func(err error) {
			form.busy.Set(false)
			if err != nil {
				form.errText.Set(a.errText(err))
				return
			}
			form.reset()
			refreshIx.Set(refreshIx.Peek() + 1)
			a.toast(a.T("common.saved"))
		})
	}

	ui.Column().Style(s.Gap(10), s.MaxWidth(640), s.Padding(16), s.Radius(10),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(func() string { return a.T("admin.users.new") }).Style(sectionStyle)
		ui.Text(func() string { return a.T("admin.users.username") }).Style(fieldLbl)
		ui.TextInput(form.username).Placeholder("alice").Label("New user username").Disabled(form.busy.Get)
		ui.Text(func() string { return a.T("admin.users.password") }).Style(fieldLbl)
		ui.TextInput(form.password).Password(true).Label("New user password").
			Placeholder("8-72 characters").Disabled(form.busy.Get)
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return a.T("admin.users.role") }).Style(fieldLbl)
			ui.SelectNamed(form.role, []string{"user", "admin"}, a.adminUserRoleName).Label("User role").Disabled(form.busy.Get)
		})
		ui.Text(form.errText).Style(errorStyle)
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.PrimaryButton(func() string {
				if form.busy.Get() {
					return a.T("common.saving")
				}
				return a.T("admin.create")
			}).Label("Submit user").Disabled(form.busy.Get).OnClick(submit)
		})
	})
}

func (a *App) adminUserEditForm(form *adminUserFormState, refreshIx *ui.Signal[int]) {
	submit := func() {
		if a.lan || form.busy.Peek() {
			return
		}
		form.errText.Set("")
		form.busy.Set(true)
		id := form.editingID.Peek()
		role := form.role.Peek()
		disabled := form.disabled.Peek()
		a.mutate(func() error {
			_, err := a.api.AdminUpdateUser(context.Background(), id, client.AdminUserUpdate{
				Role: role, Disabled: disabled,
			})
			return err
		}, func(err error) {
			form.busy.Set(false)
			if err != nil {
				form.errText.Set(a.errText(err))
				return
			}
			form.reset()
			refreshIx.Set(refreshIx.Peek() + 1)
			a.toast(a.T("common.saved"))
		})
	}

	ui.Column().Style(s.Gap(10), s.MaxWidth(640), s.Padding(16), s.Radius(10),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(func() string { return a.T("admin.users.editTitle", "name", form.username.Get()) }).Style(sectionStyle)
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return a.T("admin.users.role") }).Style(fieldLbl)
			ui.SelectNamed(form.role, []string{"user", "admin"}, a.adminUserRoleName).Label("Edit user role").Disabled(form.busy.Get)
		})
		ui.Checkbox(form.disabled, a.T("admin.users.disabled")).Label("Disable user").Disabled(form.busy.Get)
		ui.Text(form.errText).Style(errorStyle)
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.PrimaryButton(func() string {
				if form.busy.Get() {
					return a.T("common.saving")
				}
				return a.T("admin.save")
			}).Label("Save user").Disabled(form.busy.Get).OnClick(submit)
			ui.Button(func() string { return a.T("common.cancel") }).Label("Cancel user edit").
				Disabled(form.busy.Get).OnClick(func() { form.reset() })
		})
	})
}

func (a *App) adminUserRow(u client.AdminUser, form *adminUserFormState, openReset func(client.AdminUser), openDelete func(client.AdminUser)) {
	isGuest := u.Role == "guest"
	locked := isGuest || u.Current
	source := a.T("admin.users.local")
	if isGuest {
		source = a.T("admin.users.system")
	} else if u.OIDC {
		source = a.T("admin.users.oidc")
	}

	ui.Column().Style(statCard, s.Gap(8), s.Width(s.Fill), s.MaxWidth(s.Percent(100)),
		s.MinWidth(func() s.Length {
			if a.compact() {
				return 0
			}
			return 360
		})).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(func() s.Length {
				if a.compact() {
					return 0
				}
				return 180
			})).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(u.Username).Style(s.FontWeight(s.Bold), s.FontSize(15))
					if u.Current {
						ui.Text(func() string { return a.T("admin.users.you") }).Style(smallMuted)
					}
				})
				ui.Text(func() string {
					status := a.T("admin.users.enabled")
					if u.Disabled {
						status = a.T("admin.users.disabled")
					}
					return a.adminUserRoleName(u.Role) + " · " + status + " · " + source
				}).Style(smallMuted)
				ui.Text(func() string {
					return a.T("admin.users.created", "date", a.adminUserDate(u.CreatedAt))
				}).Style(smallMuted)
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Button(func() string { return a.T("admin.edit") }).Label("Edit " + u.Username).
					Disabled(a.lan || locked).OnClick(func() {
					if a.lan || locked {
						return
					}
					form.edit(u)
				})
				ui.Show(func() bool { return !isGuest && !u.OIDC }, func() {
					ui.Button(func() string { return a.T("admin.users.reset") }).Label("Reset password " + u.Username).
						Disabled(a.lan || locked).OnClick(func() {
						if a.lan || locked {
							return
						}
						openReset(u)
					})
				})
				ui.Button(func() string { return a.T("admin.delete") }).Label("Delete " + u.Username).
					Disabled(a.lan || locked).OnClick(func() {
					if a.lan || locked {
						return
					}
					openDelete(u)
				})
			})
		})
	})
}

// adminUserDate renders the server's RFC3339 timestamp in the app's
// locale. Unknown formats are shown verbatim rather than hidden.
func (a *App) adminUserDate(raw string) string {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		// Older rows may carry SQLite's "YYYY-MM-DD HH:MM:SS" default.
		t, err = time.Parse("2006-01-02 15:04:05", raw)
	}
	if err != nil {
		return raw
	}
	return i18n.FormatDate(a.locale.Peek(), t.Local(), i18n.DateOptions{Skeleton: "yMMMd"})
}

func (a *App) adminUserRoleName(role string) string {
	switch role {
	case "admin":
		return a.T("admin.users.roleAdmin")
	case "guest":
		return a.T("admin.users.roleGuest")
	default:
		return a.T("admin.users.roleUser")
	}
}
