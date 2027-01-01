package desktopui

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

var (
	authCard = s.Of(s.Width(s.Fill), s.MaxWidth(func() s.Length {
		if tvNow() {
			return 480
		}
		return 360
	}), s.Padding(func() s.Edges {
		if compactNow() {
			return s.Pad(20)
		}
		return s.Pad(28)
	}), s.Gap(12), s.Radius(14),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 24, Color: s.RGBA(0, 0, 0, 0.12)}))
	authTitle = s.Of(s.FontSize(24), s.FontWeight(s.Bold))
	fieldLbl  = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	// successStyle marks a completed action without alarming, as the web
	// UI's success banner does.
	successStyle = s.Of(s.FontSize(13), s.TextColor(s.Palette.Success))
)

func (a *App) authView() {
	if a.authMode.Get() == "register" {
		a.registerView()
		return
	}
	a.loginView()
}

func (a *App) loginView() {
	username := ui.NewSignal(a.authUser.Peek())
	password := ui.NewSignal("")
	errText := ui.NewSignal("")
	busy := ui.NewSignal(false)
	submit := func() {
		if busy.Peek() {
			return
		}
		u := strings.TrimSpace(username.Peek())
		p := password.Peek()
		if u == "" {
			errText.Set(a.T("auth.usernameRequired"))
			return
		}
		if p == "" {
			errText.Set(a.T("auth.passwordRequired"))
			return
		}
		errText.Set("")
		busy.Set(true)
		var data *client.LoginData
		a.mutate(func() error {
			var err error
			data, err = a.api.Login(context.Background(), u, p)
			return err
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				errText.Set(a.errText(err))
				return
			}
			a.onLogin(data)
		})
	}
	a.centered(func() {
		ui.Column().Style(authCard).Children(func() {
			ui.Text("fyom").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(func() string { return a.T("auth.loginTitle") }).Style(authTitle)
			ui.Text(func() string { return a.T("auth.loginSubtitle") }).Style(muted)
			if notice := a.authNotice.Get(); notice != "" {
				ui.Text(notice).Style(successStyle)
			}
			if key := a.authExpired.Get(); key != "" {
				ui.Text(func() string { return a.T(key) }).Style(errorStyle)
			}
			user := ui.TextInput(username).Placeholder(func() string { return a.T("auth.username") }).
				OnSubmit(submit).Label("Username").Style(tapTarget())
			if a.tv {
				user.AutoFocus()
			}
			ui.TextInput(password).Password(true).Placeholder(func() string { return a.T("auth.password") }).
				OnSubmit(submit).Label("Password").Style(tapTarget())
			ui.Text(errText).Style(errorStyle)
			ui.PrimaryButton(func() string {
				if busy.Get() {
					return a.T("auth.loggingIn")
				}
				return a.T("auth.login")
			}).Disabled(busy.Get).OnClick(submit).Style(tapTarget())
			if a.canManageServers() {
				ui.Text(a.serverName() + " · " + a.serverDetail()).Style(smallMuted)
				ui.Button(func() string { return a.T("servers.change") }).Label("Change server").
					Style(tapTarget()).OnClick(a.manageServers)
			}
			if sys := a.system.Get(); sys != nil && sys.GuestEnabled {
				ui.Button(func() string { return a.T("auth.continueAsGuest") }).Label("Continue as guest").
					Style(tapTarget()).Disabled(busy.Get).OnClick(func() {
					if busy.Peek() {
						return
					}
					errText.Set("")
					busy.Set(true)
					var me *client.User
					a.mutate(func() error {
						a.api.Logout()
						a.store.Clear(a.tokenKey)
						var err error
						me, err = a.api.Me(context.Background())
						return err
					}, func(err error) {
						busy.Set(false)
						if err != nil {
							errText.Set(a.errText(err))
							return
						}
						a.authNotice.Set("")
						a.authExpired.Set("")
						a.user.Set(me)
						a.applyLocale(me, a.system.Peek(), "")
						a.router.Replace("/")
					})
				})
			}
			if oidc := a.oidc.Get(); oidc != nil && oidc.Enabled {
				if a.oidcWaiting.Get() {
					ui.Text(func() string { return a.T("auth.oidcWaiting") }).Style(muted)
					ui.Button(func() string { return a.T("common.cancel") }).Label("Cancel SSO").
						Style(tapTarget()).OnClick(func() { a.cancelOIDC() })
				} else {
					displayName := strings.TrimSpace(oidc.DisplayName)
					if displayName == "" {
						displayName = "SSO"
					}
					ui.Button(func() string { return a.T("auth.oidcSignInWith", "name", displayName) }).Label("SSO sign in").
						Style(tapTarget()).Disabled(busy.Get).OnClick(func() { a.startOIDC(errText) })
				}
			}
			if sys := a.system.Get(); sys != nil && sys.AllowRegistration {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(func() string { return a.T("auth.noAccount") }).Style(muted)
					ui.Button(func() string { return a.T("auth.createAccount") }).Label("Register").
						Style(tapTarget()).OnClick(func() {
						a.authNotice.Set("")
						a.authMode.Set("register")
					})
				})
			}
		})
	})
}

func (a *App) registerView() {
	username := ui.NewSignal("")
	password := ui.NewSignal("")
	confirm := ui.NewSignal("")
	errText := ui.NewSignal("")
	busy := ui.NewSignal(false)
	submit := func() {
		if busy.Peek() {
			return
		}
		u := strings.TrimSpace(username.Peek())
		p := password.Peek()
		if u == "" {
			errText.Set(a.T("auth.usernameRequired"))
			return
		}
		if !atLeast(len(u), 3) || !safeUsername(u) {
			errText.Set(a.T("auth.usernameInvalid"))
			return
		}
		if p == "" {
			errText.Set(a.T("auth.passwordRequired"))
			return
		}
		if !atLeast(len(p), 6) {
			errText.Set(a.T("auth.passwordShort"))
			return
		}
		if p != confirm.Peek() {
			errText.Set(a.T("auth.confirmMismatch"))
			return
		}
		errText.Set("")
		busy.Set(true)
		a.mutate(func() error {
			_, err := a.api.Register(context.Background(), u, p)
			return err
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				errText.Set(a.errText(err))
				return
			}
			// Match the web UI: the account is created, but the user
			// signs in explicitly. Drop the token Register stored so
			// the login form starts anonymous.
			a.api.Logout()
			a.authUser.Set(u)
			a.authNotice.Set(a.T("auth.accountCreated"))
			a.authExpired.Set("")
			a.authMode.Set("login")
		})
	}
	a.centered(func() {
		ui.Column().Style(authCard).Children(func() {
			ui.Text("fyom").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(func() string { return a.T("auth.registerTitle") }).Style(authTitle)
			user := ui.TextInput(username).Placeholder(func() string { return a.T("auth.username") }).
				OnSubmit(submit).Label("Username").Style(tapTarget())
			if a.tv {
				user.AutoFocus()
			}
			ui.TextInput(password).Password(true).Placeholder(func() string { return a.T("auth.password") }).
				OnSubmit(submit).Label("Password").Style(tapTarget())
			ui.TextInput(confirm).Password(true).Placeholder(func() string { return a.T("auth.confirmPassword") }).
				OnSubmit(submit).Label("Confirm password").Style(tapTarget())
			ui.Text(errText).Style(errorStyle)
			ui.PrimaryButton(func() string {
				if busy.Get() {
					return a.T("auth.registering")
				}
				return a.T("auth.register")
			}).Disabled(busy.Get).OnClick(submit).Style(tapTarget())
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(func() string { return a.T("auth.haveAccount") }).Style(muted)
				ui.Button(func() string { return a.T("auth.signIn") }).Label("Sign in").
					Style(tapTarget()).OnClick(func() { a.authMode.Set("login") })
			})
		})
	})
}

const usernameChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-"

func safeUsername(u string) bool {
	if len(u) == 0 {
		return false
	}
	for _, r := range u {
		if !strings.ContainsRune(usernameChars, r) {
			return false
		}
	}
	return true
}
