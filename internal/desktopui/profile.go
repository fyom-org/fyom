package desktopui

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// validAudioLangList reports whether every comma-separated token is
// a plausible language tag (2-3 letter primary subtag, optional
// region). Empty input is valid (clears the preference).
func validAudioLangList(raw string) bool {
	for _, part := range strings.Split(raw, ",") {
		tok := strings.TrimSpace(strings.ToLower(part))
		if tok == "" {
			continue
		}
		primary, rest, _ := strings.Cut(tok, "-")
		if len(primary) != 2 && len(primary) != 3 {
			return false
		}
		for _, r := range primary {
			if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz", r) {
				return false
			}
		}
		if strings.Contains(tok, "-") && rest == "" {
			return false
		}
	}
	return true
}

func localeName(code string) string {
	switch code {
	case "zh":
		return "中文"
	case "ja":
		return "日本語"
	case "en":
		return "English"
	}
	return code
}

func (a *App) profilePage() {
	user := a.user.Get()
	ui.ScrollView().Style(a.pagePad()).Children(func() {
		ui.Column().Style(s.Gap(14), s.Width(s.Fill), s.AlignSelf(s.Center), s.MaxWidth(func() s.Length {
			if a.tv {
				return 640
			}
			return 520
		})).Children(func() {
			ui.Text(func() string { return a.T("profile.title") }).Style(titleStyle)
			if a.canManageServers() {
				ui.Column().Style(s.Gap(4), s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Surface)).Children(func() {
					ui.Text(func() string { return a.T("servers.current") }).Style(fieldLbl)
					ui.Text(a.serverName()).Style(s.FontWeight(s.Bold))
					ui.Text(a.serverDetail()).Style(smallMuted)
					ui.Button(func() string { return a.T("servers.change") }).Label("Change server").
						Style(tapTarget()).OnClick(a.manageServers)
				})
			}
			if user != nil {
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Text(func() string { return a.T("profile.username") }).Style(fieldLbl)
					ui.Text(user.Username).Style(s.FontWeight(s.Bold))
				})
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Text(func() string { return a.T("profile.role") }).Style(fieldLbl)
					ui.Text(user.Role)
				})
				if user.IsGuest() {
					ui.Text(func() string { return a.T("profile.guestNote") }).Style(muted)
				}
			}
			lang := ui.NewSignal(a.locale.Peek())
			audioLangs := ui.NewSignal("")
			subtitleLangs := ui.NewSignal("")
			if user != nil {
				audioLangs.Set(user.PreferredAudioLangs)
				subtitleLangs.Set(user.PreferredSubtitleLangs)
			}
			langErr := ui.NewSignal("")
			savePreferences := func() {
				wantLang := lang.Peek()
				wantAudio := audioLangs.Peek()
				wantSub := subtitleLangs.Peek()
				if !validAudioLangList(wantAudio) {
					langErr.Set(a.T("profile.audioLangsInvalid"))
					return
				}
				if !validAudioLangList(wantSub) {
					langErr.Set(a.T("profile.subtitleLangsInvalid"))
					return
				}
				a.mutate(func() error {
					updated, err := a.api.UpdatePreferences(context.Background(), wantLang, wantAudio, wantSub)
					if err == nil && updated != nil {
						a.pendingUser = updated
					}
					return err
				}, func(err error) {
					if err != nil {
						langErr.Set(a.errText(err))
						return
					}
					langErr.Set("")
					if a.pendingUser != nil {
						a.user.Set(a.pendingUser)
						if a.pendingUser.PreferredAudioLangs != "" {
							audioLangs.Set(a.pendingUser.PreferredAudioLangs)
						}
						if a.pendingUser.PreferredSubtitleLangs != "" {
							subtitleLangs.Set(a.pendingUser.PreferredSubtitleLangs)
						}
					}
					a.locale.Set(wantLang)
					a.toast(a.T("common.saved"))
				})
			}
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(func() string { return a.T("profile.language") }).Style(fieldLbl)
				a.selectNamed(lang, SupportedLocales, localeName).Label("Language").Style(s.Width(180), tapTarget())
			})
			seasonsOn := ui.NewSignal(a.seasonsExpanded.Get())
			ui.Watch(a.seasonsExpanded.Get, func(on, _ bool) {
				if seasonsOn.Peek() != on {
					seasonsOn.Set(on)
				}
			})
			ui.Watch(seasonsOn.Get, func(on, _ bool) {
				a.setSeasonsExpanded(on)
			})
			ui.Checkbox(seasonsOn, a.T("profile.defaultExpandSeasons")).Label("Default expand seasons")
			ui.Text(func() string { return a.T("profile.defaultExpandSeasonsHint") }).Style(smallMuted)
			castOn := ui.NewSignal(a.showCast.Get())
			ui.Watch(a.showCast.Get, func(on, _ bool) {
				if castOn.Peek() != on {
					castOn.Set(on)
				}
			})
			ui.Watch(castOn.Get, func(on, _ bool) {
				a.setShowCast(on)
			})
			ui.Checkbox(castOn, a.T("profile.showCast")).Label("Show cast")
			ui.Text(func() string { return a.T("profile.showCastHint") }).Style(smallMuted)
			densityIndex := func(density string) int {
				if density == libraryDensityCompact {
					return 1
				}
				return 0
			}
			densityIx := ui.NewSignal(densityIndex(a.libraryDensity.Get()))
			ui.Watch(a.libraryDensity.Get, func(density, _ string) {
				densityIx.Set(densityIndex(density))
			})
			viewIndex := func(view string) int {
				if view == libraryViewList {
					return 1
				}
				return 0
			}
			viewIx := ui.NewSignal(viewIndex(a.libraryView.Get()))
			ui.Watch(a.libraryView.Get, func(view, _ string) {
				viewIx.Set(viewIndex(view))
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(func() string { return a.T("profile.view") }).Style(fieldLbl)
				ui.Segmented(viewIx,
					a.T("profile.viewGrid"), a.T("profile.viewList")).
					Label(a.T("profile.view")).OnChange(func() {
					if viewIx.Peek() == 1 {
						a.setLibraryView(libraryViewList)
						return
					}
					a.setLibraryView(libraryViewGrid)
				})
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(func() string { return a.T("profile.density") }).Style(fieldLbl)
				ui.Segmented(densityIx,
					a.T("profile.densityComfortable"), a.T("profile.densityCompact")).
					Label(a.T("profile.density")).OnChange(func() {
					if densityIx.Peek() == 1 {
						a.setLibraryDensity(libraryDensityCompact)
						return
					}
					a.setLibraryDensity(libraryDensityComfortable)
				})
			})
			if user != nil && !user.IsGuest() {
				ui.TextInput(audioLangs).Placeholder("ja, en").Label("Preferred audio languages").Style(tapTarget())
				ui.Text(func() string { return a.T("profile.audioLangsHint") }).Style(smallMuted)
				ui.TextInput(subtitleLangs).Placeholder("zh, en").Label("Preferred subtitle languages").Style(tapTarget())
				ui.Text(func() string { return a.T("profile.subtitleLangsHint") }).Style(smallMuted)
			}
			ui.PrimaryButton(func() string { return a.T("common.save") }).Label("Save preferences").
				Style(tapTarget()).OnClick(savePreferences)
			ui.Text(langErr).Style(errorStyle)
			if user != nil && !user.IsGuest() {
				a.passwordSection()
			}
			ui.Button(func() string { return a.T("nav.logout") }).Label("Log out").
				Style(tapTarget()).OnClick(func() { a.logout() })
		})
	})
}

func (a *App) passwordSection() {
	oldPw := ui.NewSignal("")
	newPw := ui.NewSignal("")
	confirm := ui.NewSignal("")
	errText := ui.NewSignal("")
	busy := ui.NewSignal(false)
	submit := func() {
		if busy.Peek() {
			return
		}
		if strings.TrimSpace(oldPw.Peek()) == "" {
			errText.Set(a.T("auth.passwordRequired"))
			return
		}
		if !atLeast(len(newPw.Peek()), 6) {
			errText.Set(a.T("auth.passwordShort"))
			return
		}
		if newPw.Peek() != confirm.Peek() {
			errText.Set(a.T("auth.confirmMismatch"))
			return
		}
		errText.Set("")
		busy.Set(true)
		a.mutate(func() error {
			return a.api.ChangePassword(context.Background(), oldPw.Peek(), newPw.Peek())
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				errText.Set(a.errText(err))
				return
			}
			oldPw.Set("")
			newPw.Set("")
			confirm.Set("")
			a.toast(a.T("profile.passwordChanged"))
		})
	}
	ui.Text(func() string { return a.T("profile.changePassword") }).Style(sectionStyle)
	ui.Text(func() string { return a.T("profile.oldPassword") }).Style(fieldLbl)
	ui.TextInput(oldPw).Password(true).Placeholder(func() string { return a.T("profile.oldPassword") }).
		OnSubmit(submit).Label("Current password").Style(tapTarget())
	ui.Text(func() string { return a.T("profile.newPassword") }).Style(fieldLbl)
	ui.TextInput(newPw).Password(true).Placeholder(func() string { return a.T("profile.newPassword") }).
		OnSubmit(submit).Label("New password").Style(tapTarget())
	ui.Text(func() string { return a.T("profile.confirmNew") }).Style(fieldLbl)
	ui.TextInput(confirm).Password(true).Placeholder(func() string { return a.T("profile.confirmNew") }).
		OnSubmit(submit).Label("Confirm new password").Style(tapTarget())
	ui.Text(errText).Style(errorStyle)
	ui.PrimaryButton(func() string {
		if busy.Get() {
			return a.T("common.saving")
		}
		return a.T("profile.changePassword")
	}).Disabled(busy.Get).OnClick(submit).Style(tapTarget())
}
