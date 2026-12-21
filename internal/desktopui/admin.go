package desktopui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// adminGuardPage renders the forbidden notice for non-admin users.
func (a *App) adminGuardPage() {
	ui.Column().Style(a.pagePad()).Children(func() {
		ui.Text(func() string { return a.T("admin.forbidden") }).Style(errorStyle)
		ui.Link(func() string { return a.T("nav.home") }, "/").Style(tapTarget())
	})
}

// adminReadOnlyNotice tells a phone user that admin pages only read:
// changes belong to the server's web admin.
func (a *App) adminReadOnlyNotice() {
	if !a.lan {
		return
	}
	ui.Text(func() string { return a.T("admin.readOnly") }).Style(muted)
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func parseListValue(stored, fallback string) []string {
	if stored == "" {
		stored = fallback
	}
	var arr []string
	if err := json.Unmarshal([]byte(stored), &arr); err == nil {
		return arr
	}
	return splitList(stored)
}

func splitList(text string) []string {
	parts := strings.Split(text, ",")
	out := []string{}
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func encodeList(items []string) string {
	if items == nil {
		items = []string{}
	}
	data, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(data)
}

// confirmDialogInto renders a modal confirmation bound to open/text;
// onConfirm runs when the confirm button is pressed.
func (a *App) confirmDialogInto(open *ui.Signal[bool], text *ui.Signal[string], onConfirm func()) {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(s.Padding(20), s.Gap(14), s.MinWidth(320))
		ui.Text(text).Style(s.FontSize(15))
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			ui.Button(func() string { return a.T("common.cancel") }).Label("Cancel").
				OnClick(func() { open.Set(false) })
			ui.PrimaryButton(func() string { return a.T("admin.delete") }).Label("Confirm delete").
				Disabled(a.lan).OnClick(func() {
				open.Set(false)
				if a.lan {
					return
				}
				if onConfirm != nil {
					onConfirm()
				}
			})
		})
	})
}

var statCard = s.Of(s.Padding(16), s.Gap(4), s.Radius(10), s.Background(s.Palette.Background),
	s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.MinWidth(170))
var statValue = s.Of(s.FontSize(28), s.FontWeight(s.Bold))

func (a *App) adminSettingsPage() {
	data := ui.NewAsync(func() string { return "settings" }, func(ctx context.Context, _ string) (map[string]string, error) {
		return a.api.AdminSettings(ctx)
	})
	ui.ScrollView().Style(a.pagePad()).Children(func() {
		ui.Text(func() string { return a.T("admin.settings") }).Style(titleStyle)
		a.adminReadOnlyNotice()
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					a.settingsForm(data.Get())
				})
			})
		})
	})
}

func (a *App) settingsForm(m map[string]string) {
	if m == nil {
		m = map[string]string{}
	}
	get := func(k string) string { return m[k] }
	allowReg := ui.NewSignal(get("allow_registration") == "true")
	guestEn := ui.NewSignal(get("guest_enabled") == "true")
	locale := ui.NewSignal(get("default_locale"))
	if locale.Peek() == "" {
		locale.Set("en")
	}
	oidcOn := ui.NewSignal(get("oidc_enabled") == "true")
	issuer := ui.NewSignal(get("oidc_issuer"))
	clientID := ui.NewSignal(get("oidc_client_id"))
	secret := ui.NewSignal("")
	secretSet := get("oidc_client_secret_configured") == "true"
	redirectURI := ui.NewSignal(get("oidc_redirect_uri"))
	scopes := ui.NewSignal(strings.Join(parseListValue(get("oidc_scopes"), ""), ", "))
	displayName := ui.NewSignal(get("oidc_display_name"))
	autoReg := ui.NewSignal(get("oidc_auto_register") == "true")
	linkEmail := ui.NewSignal(get("oidc_link_by_verified_email") == "true")
	usernameClaim := ui.NewSignal(get("oidc_username_claim"))
	adminClaim := ui.NewSignal(get("oidc_admin_claim"))
	adminValues := ui.NewSignal(strings.Join(parseListValue(get("oidc_admin_values"), ""), ", "))
	errText := ui.NewSignal("")
	busy := ui.NewSignal(false)

	field := func(labelKey string, sig *ui.Signal[string], label, placeholder string, password ...bool) {
		ui.Text(func() string { return a.T(labelKey) }).Style(fieldLbl)
		input := ui.TextInput(sig)
		if len(password) != 0 && password[0] {
			input = input.Password(true)
		}
		input.Placeholder(placeholder).Label(label)
	}

	ui.Column().Style(s.Gap(12), s.MaxWidth(560)).Disabled(a.lan).Children(func() {
		ui.Checkbox(allowReg, a.T("admin.settings.allowRegistration"))
		ui.Checkbox(guestEn, a.T("admin.settings.guestEnabled"))
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return a.T("admin.settings.defaultLocale") }).Style(fieldLbl)
			ui.SelectNamed(locale, SupportedLocales, localeName).Label("Default language")
		})
		ui.Text(func() string { return a.T("admin.settings.oidc") }).Style(sectionStyle)
		ui.Checkbox(oidcOn, a.T("admin.settings.oidcEnabled"))
		field("admin.settings.oidcIssuer", issuer, "OIDC issuer", "https://idp.example.com")
		field("admin.settings.oidcClientId", clientID, "OIDC client ID", "")
		if secretSet {
			ui.Text(func() string { return a.T("admin.settings.oidcSecretConfigured") }).Style(smallMuted)
		}
		field("admin.settings.oidcSecret", secret, "OIDC client secret", "••••••••", true)
		field("admin.settings.oidcRedirectUri", redirectURI, "OIDC redirect URI", "fyom://auth/callback")
		field("admin.settings.oidcScopes", scopes, "OIDC scopes", "openid, profile, email")
		field("admin.settings.oidcDisplayName", displayName, "OIDC display name", "SSO")
		ui.Checkbox(autoReg, a.T("admin.settings.oidcAutoRegister"))
		ui.Checkbox(linkEmail, a.T("admin.settings.oidcLinkEmail"))
		field("admin.settings.oidcUsernameClaim", usernameClaim, "OIDC username claim", "preferred_username")
		field("admin.settings.oidcAdminClaim", adminClaim, "OIDC admin claim", "")
		field("admin.settings.oidcAdminValues", adminValues, "OIDC admin values", "")
		ui.Text(errText).Style(errorStyle)
		ui.PrimaryButton(func() string {
			if busy.Get() {
				return a.T("common.saving")
			}
			return a.T("admin.save")
		}).Label("Save settings").Disabled(busy.Get).OnClick(func() {
			if a.lan || busy.Peek() {
				return
			}
			busy.Set(true)
			errText.Set("")
			values := map[string]string{
				"allow_registration":          boolStr(allowReg.Peek()),
				"default_locale":              locale.Peek(),
				"guest_enabled":               boolStr(guestEn.Peek()),
				"oidc_enabled":                boolStr(oidcOn.Peek()),
				"oidc_issuer":                 strings.TrimSpace(issuer.Peek()),
				"oidc_client_id":              strings.TrimSpace(clientID.Peek()),
				"oidc_client_secret":          secret.Peek(),
				"oidc_redirect_uri":           strings.TrimSpace(redirectURI.Peek()),
				"oidc_scopes":                 encodeList(splitList(scopes.Peek())),
				"oidc_display_name":           strings.TrimSpace(displayName.Peek()),
				"oidc_auto_register":          boolStr(autoReg.Peek()),
				"oidc_link_by_verified_email": boolStr(linkEmail.Peek()),
				"oidc_username_claim":         strings.TrimSpace(usernameClaim.Peek()),
				"oidc_admin_claim":            strings.TrimSpace(adminClaim.Peek()),
				"oidc_admin_values":           encodeList(splitList(adminValues.Peek())),
			}
			a.mutate(func() error {
				return a.api.UpdateAdminSettings(context.Background(), values)
			}, func(err error) {
				busy.Set(false)
				if err != nil {
					errText.Set(a.errText(err))
					return
				}
				secret.Set("")
				a.toast(a.T("common.saved"))
			})
		})
	})
}

func (a *App) adminSystemPage() {
	refreshIx := ui.NewSignal(0)
	stats := ui.NewAsync(func() int { return refreshIx.Get() }, func(ctx context.Context, _ int) (*client.AdminStats, error) {
		return a.api.AdminStats(ctx)
	})
	jobs := ui.NewAsync(func() int { return refreshIx.Get() }, func(ctx context.Context, _ int) (*client.ImportJobList, error) {
		return a.api.AdminImportJobs(ctx, 1, 20)
	})
	ui.ScrollView().Style(a.pagePad()).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return a.T("admin.system") }).Style(titleStyle)
			ui.Spacer()
			ui.Button(func() string { return a.T("admin.system.refresh") }).Label("Refresh system").
				OnClick(func() { refreshIx.Set(refreshIx.Peek() + 1) })
		})
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					st := stats.Get()
					if st == nil {
						return
					}
					ui.Row().Style(s.Gap(12), s.Wrap(true)).Children(func() {
						ui.Column().Style(statCard).Children(func() {
							ui.Textf("%d", st.Library.TotalItems).Style(statValue)
							ui.Text(a.T("admin.system.libraryItems")).Style(smallMuted)
							ui.Text(fmt.Sprintf("%d %s · %d %s · %d %s", st.Library.Movies, a.T("admin.system.movies"),
								st.Library.Shows, a.T("admin.system.shows"), st.Library.Episodes, a.T("admin.system.episodes"))).Style(smallMuted)
						})
						ui.Column().Style(statCard).Children(func() {
							ui.Textf("%d/%d", st.Imports.Done, st.Imports.Total).Style(statValue)
							ui.Text(a.T("admin.system.imports")).Style(smallMuted)
							switch {
							case st.Imports.Running != 0:
								ui.Text(a.T("admin.system.running", "count", st.Imports.Running)).Style(smallMuted)
							case st.Imports.Error != 0:
								ui.Text(a.T("admin.system.failed", "count", st.Imports.Error)).Style(errorStyle)
							default:
								ui.Text(a.T("admin.system.noIssues")).Style(smallMuted)
							}
						})
						ui.Column().Style(statCard).Children(func() {
							ui.Textf("%d/%d", st.Providers.Enabled, st.Providers.Total).Style(statValue)
							ui.Text(a.T("admin.system.providersActive")).Style(smallMuted)
						})
						ui.Column().Style(statCard).Children(func() {
							ui.Textf("%d", st.Users.Total).Style(statValue)
							ui.Text(a.T("admin.system.users")).Style(smallMuted)
							ui.Text(a.T("admin.system.admins", "count", st.Users.Admins)).Style(smallMuted)
						})
					})
				})
			})
		})
		ui.Text(func() string { return a.T("admin.system.recentJobs") }).Style(sectionStyle)
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					list := jobs.Get()
					if list == nil || len(list.Items) == 0 {
						ui.Text(func() string { return a.T("admin.system.noJobs") }).Style(muted)
						return
					}
					for i := range list.Items {
						job := list.Items[i]
						ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(6, 0)).Children(func() {
							ui.Text(job.Status).Style(s.FontWeight(s.Bold))
							src := job.SourcePath
							if src == "" {
								src = a.T("admin.system.unknownPath")
							}
							ui.Text(src).Style(s.Grow(1), s.MaxLines(1))
							ui.Text(fmt.Sprintf("%s · %d/%d · +%d ~%d", job.Stage, job.DoneItems, job.TotalItems, job.ImportedItems, job.UpdatedItems)).Style(smallMuted)
						})
					}
				})
			})
		})
	})
}

type missingBundle struct {
	libs []client.AdminLibrary
	list *client.MissingList
}

func (a *App) adminMissingPage() {
	libSel := ui.NewSignal("")
	refreshIx := ui.NewSignal(0)
	confirmOpen := ui.NewSignal(false)
	confirmText := ui.NewSignal("")
	var confirmAction func()
	bundle := ui.NewAsync(func() string {
		return libSel.Get() + "|" + fmt.Sprint(refreshIx.Get())
	}, func(ctx context.Context, key string) (*missingBundle, error) {
		libs, err := a.api.AdminLibraries(ctx)
		if err != nil {
			return nil, err
		}
		lid := strings.SplitN(key, "|", 2)[0]
		list, err := a.api.AdminMissing(ctx, 1, 100, lid)
		if err != nil {
			return nil, err
		}
		return &missingBundle{libs: libs, list: list}, nil
	})

	ui.ScrollView().Style(a.pagePad()).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return a.T("admin.missing") }).Style(titleStyle)
			ui.Spacer()
			ui.Button(func() string { return a.T("admin.missing.deleteAll") }).Label("Delete all missing").
				Disabled(a.lan).OnClick(func() {
				if a.lan {
					return
				}
				confirmText.Set(a.T("admin.missing.confirmDeleteAll"))
				confirmAction = func() {
					lid := libSel.Peek()
					a.mutate(func() error {
						return a.api.AdminDeleteMissing(context.Background(), lid)
					}, func(err error) {
						if err != nil {
							a.toast(a.errText(err))
							return
						}
						refreshIx.Set(refreshIx.Peek() + 1)
						a.toast(a.T("common.saved"))
					})
				}
				confirmOpen.Set(true)
			})
		})
		a.adminReadOnlyNotice()
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					b := bundle.Get()
					if b == nil {
						return
					}
					options := []string{""}
					for _, l := range b.libs {
						options = append(options, l.ID)
					}
					ui.SelectNamed(libSel, options, func(v string) string {
						if v == "" {
							return a.T("common.all")
						}
						for _, l := range b.libs {
							if l.ID == v {
								return l.Name
							}
						}
						return v
					}).Label("Library filter")
					if b.list == nil || len(b.list.Items) == 0 {
						ui.Text(func() string { return a.T("admin.missing.empty") }).Style(muted)
						return
					}
					libName := map[string]string{}
					for _, l := range b.libs {
						libName[l.ID] = l.Name
					}
					for i := range b.list.Items {
						item := b.list.Items[i]
						ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(6, 0)).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(0)).Children(func() {
								ui.Text(item.Title).Style(s.FontWeight(s.Bold), s.MaxLines(1))
								ui.Text(libName[item.LibraryID]).Style(smallMuted)
							})
							ui.Button(func() string { return a.T("admin.delete") }).Label("Delete " + item.Title).
								Disabled(a.lan).OnClick(func() {
								if a.lan {
									return
								}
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
							})
						})
					}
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
