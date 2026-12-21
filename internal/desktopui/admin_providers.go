package desktopui

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

const redactedSecret = "********"

type providerFormState struct {
	id, displayName, typ      *ui.Signal[string]
	bucket, region, accessKey *ui.Signal[string]
	secret, token             *ui.Signal[string]
	endpoint, prefix, cdn     *ui.Signal[string]
	pathStyle, signExpire     *ui.Signal[string]
	enabled                   *ui.Signal[bool]
	editingID, errText        *ui.Signal[string]
	busy                      *ui.Signal[bool]
}

func newProviderFormState() *providerFormState {
	return &providerFormState{
		id: ui.NewSignal(""), displayName: ui.NewSignal(""), typ: ui.NewSignal("s3"),
		bucket: ui.NewSignal(""), region: ui.NewSignal(""), accessKey: ui.NewSignal(""),
		secret: ui.NewSignal(""), token: ui.NewSignal(""), endpoint: ui.NewSignal(""),
		prefix: ui.NewSignal(""), cdn: ui.NewSignal(""), pathStyle: ui.NewSignal("auto"),
		signExpire: ui.NewSignal(""), enabled: ui.NewSignal(true),
		editingID: ui.NewSignal(""), errText: ui.NewSignal(""), busy: ui.NewSignal(false),
	}
}

func (st *providerFormState) reset() {
	st.id.Set("")
	st.displayName.Set("")
	st.typ.Set("s3")
	st.bucket.Set("")
	st.region.Set("")
	st.accessKey.Set("")
	st.secret.Set("")
	st.token.Set("")
	st.endpoint.Set("")
	st.prefix.Set("")
	st.cdn.Set("")
	st.pathStyle.Set("auto")
	st.signExpire.Set("")
	st.enabled.Set(true)
	st.editingID.Set("")
	st.errText.Set("")
}

func (st *providerFormState) fill(p client.Provider) {
	cfg := parseProviderConfig(p.Config)
	st.editingID.Set(p.ID)
	st.id.Set(p.ID)
	st.displayName.Set(p.DisplayName)
	st.typ.Set(p.Type)
	st.enabled.Set(p.Enabled)
	st.bucket.Set(configString(cfg, "bucket"))
	st.region.Set(configString(cfg, "region"))
	st.accessKey.Set(configString(cfg, "access_key_id"))
	st.secret.Set("")
	st.token.Set("")
	st.endpoint.Set(configString(cfg, "endpoint"))
	st.prefix.Set(configString(cfg, "path_prefix"))
	st.cdn.Set(configString(cfg, "cdn_base_url"))
	st.pathStyle.Set("auto")
	if v, ok := cfg["force_path_style"].(bool); ok {
		if v {
			st.pathStyle.Set("force")
		} else {
			st.pathStyle.Set("off")
		}
	}
	st.signExpire.Set("")
	if v, ok := cfg["sign_url_expire"].(float64); ok && v != 0 {
		st.signExpire.Set(strconv.Itoa(int(v)))
	}
	if p.Type == "remote_fyom" && st.endpoint.Peek() == "" {
		st.endpoint.Set(configString(cfg, "base_url"))
	}
	st.errText.Set("")
}

func parseProviderConfig(raw string) map[string]any {
	out := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func configString(cfg map[string]any, key string) string {
	if v, ok := cfg[key].(string); ok {
		return v
	}
	return ""
}

func providerSummary(p client.Provider) string {
	if p.Type != "s3" {
		return ""
	}
	cfg := parseProviderConfig(p.Config)
	parts := []string{}
	for _, k := range []string{"bucket", "region", "endpoint"} {
		if v := configString(cfg, k); v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " · ")
}

func (a *App) adminProvidersPage() {
	refreshIx := ui.NewSignal(0)
	form := newProviderFormState()
	confirmOpen := ui.NewSignal(false)
	confirmText := ui.NewSignal("")
	var pending *client.Provider

	providers := ui.NewAsync(func() int { return refreshIx.Get() }, func(ctx context.Context, _ int) ([]client.Provider, error) {
		return a.api.AdminProviders(ctx)
	})

	ui.ScrollView().Style(a.pagePad()).Children(func() {
		ui.Text(func() string { return a.T("admin.providers") }).Style(titleStyle)
		a.adminReadOnlyNotice()
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					list := providers.Get()
					ui.Show(func() bool { return !a.lan }, func() {
						a.providerFormView(form, refreshIx)
					})
					for i := range list {
						p := list[i]
						a.providerRow(p, form, refreshIx, func(pr *client.Provider) {
							pending = pr
							confirmText.Set(a.T("admin.confirmDeleteNamed", "name", pr.DisplayName))
							confirmOpen.Set(true)
						})
					}
				})
			})
		})
	})
	a.confirmDialogInto(confirmOpen, confirmText, func() {
		if pending == nil {
			return
		}
		id := pending.ID
		a.mutate(func() error {
			return a.api.AdminDeleteProvider(context.Background(), id)
		}, func(err error) {
			if err != nil {
				a.toast(a.errText(err))
				return
			}
			refreshIx.Set(refreshIx.Peek() + 1)
		})
	})
}

func (a *App) providerFormView(st *providerFormState, refreshIx *ui.Signal[int]) {
	field := func(labelKey string, sig *ui.Signal[string], label, placeholder string, password ...bool) {
		ui.Text(func() string { return a.T(labelKey) }).Style(fieldLbl)
		input := ui.TextInput(sig)
		if len(password) != 0 && password[0] {
			input = input.Password(true)
		}
		input.Placeholder(placeholder).Label(label)
	}
	submit := func() {
		if a.lan || st.busy.Peek() {
			return
		}
		editing := st.editingID.Peek() != ""
		id := strings.TrimSpace(st.id.Peek())
		if !editing && (id == "" || strings.Contains(id, " ") || !atLeast(65, len(id)+1)) {
			st.errText.Set(a.T("api_error.validation_error"))
			return
		}
		if strings.TrimSpace(st.displayName.Peek()) == "" {
			st.errText.Set(a.T("api_error.validation_error"))
			return
		}
		config := map[string]any{}
		if st.typ.Peek() == "s3" {
			secret := strings.TrimSpace(st.secret.Peek())
			if st.bucket.Peek() == "" || st.region.Peek() == "" || st.accessKey.Peek() == "" || (secret == "" && !editing) {
				st.errText.Set(a.T("api_error.validation_error"))
				return
			}
			config["bucket"] = strings.TrimSpace(st.bucket.Peek())
			config["region"] = strings.TrimSpace(st.region.Peek())
			config["access_key_id"] = strings.TrimSpace(st.accessKey.Peek())
			if secret != "" {
				config["secret_access_key"] = secret
			} else if editing {
				config["secret_access_key"] = redactedSecret
			}
			if tok := strings.TrimSpace(st.token.Peek()); tok != "" {
				config["session_token"] = tok
			} else if editing {
				config["session_token"] = redactedSecret
			}
			for key, val := range map[string]*ui.Signal[string]{
				"endpoint": st.endpoint, "path_prefix": st.prefix, "cdn_base_url": st.cdn,
			} {
				if t := strings.TrimSpace(val.Peek()); t != "" {
					config[key] = t
				}
			}
			switch st.pathStyle.Peek() {
			case "force":
				config["force_path_style"] = true
			case "off":
				config["force_path_style"] = false
			}
			if hours, err := strconv.Atoi(strings.TrimSpace(st.signExpire.Peek())); err == nil && hours != 0 {
				config["sign_url_expire"] = hours
			}
		} else if t := strings.TrimSpace(st.endpoint.Peek()); t != "" {
			config["base_url"] = t
		}
		st.errText.Set("")
		st.busy.Set(true)
		display := strings.TrimSpace(st.displayName.Peek())
		enabled := st.enabled.Peek()
		typ := st.typ.Peek()
		a.mutate(func() error {
			if editing {
				_, err := a.api.AdminUpdateProvider(context.Background(), st.editingID.Peek(), &display, config, &enabled)
				return err
			}
			_, err := a.api.AdminCreateProvider(context.Background(), id, typ, display, config, enabled)
			return err
		}, func(err error) {
			st.busy.Set(false)
			if err != nil {
				st.errText.Set(a.errText(err))
				return
			}
			st.reset()
			refreshIx.Set(refreshIx.Peek() + 1)
			a.toast(a.T("common.saved"))
		})
	}

	ui.Column().Style(s.Gap(10), s.MaxWidth(640), s.Padding(16), s.Radius(10),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(func() string {
			if st.editingID.Get() != "" {
				return a.T("admin.edit")
			}
			return a.T("admin.providers.new")
		}).Style(sectionStyle)
		field("admin.providers.id", st.id, "Provider ID", "my-s3")
		field("admin.providers.displayName", st.displayName, "Display name", "")
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return a.T("admin.providers.type") }).Style(fieldLbl)
			if st.editingID.Get() != "" {
				ui.Text(a.providerTypeName(st.typ.Get()))
			} else {
				ui.SelectNamed(st.typ, []string{"s3", "remote_fyom"}, a.providerTypeName).Label("Provider type")
			}
		})
		ui.Checkbox(st.enabled, a.T("admin.providers.enabled"))
		field("admin.providers.bucket", st.bucket, "Bucket", "my-bucket")
		field("admin.providers.region", st.region, "Region", "us-east-1")
		field("admin.providers.accessKeyId", st.accessKey, "Access key ID", "")
		field("admin.providers.secretKey", st.secret, "Secret access key", redactedSecret, true)
		if st.editingID.Get() != "" {
			ui.Text(func() string { return a.T("admin.providers.secretKept") }).Style(smallMuted)
		}
		field("admin.providers.sessionToken", st.token, "Session token", "", true)
		field("admin.providers.endpoint", st.endpoint, "Endpoint", "https://s3.example.com")
		field("admin.providers.pathPrefix", st.prefix, "Path prefix", "")
		field("admin.providers.cdnBaseUrl", st.cdn, "CDN base URL", "https://cdn.example.com")
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return a.T("admin.providers.forcePathStyle") }).Style(fieldLbl)
			ui.SelectNamed(st.pathStyle, []string{"auto", "force", "off"}, func(v string) string {
				switch v {
				case "force":
					return a.T("admin.pathStyleForce")
				case "off":
					return a.T("admin.pathStyleOff")
				}
				return a.T("admin.pathStyleAuto")
			}).Label("Force path style")
		})
		field("admin.providers.signExpire", st.signExpire, "Presign expiry hours", "")
		ui.Text(st.errText).Style(errorStyle)
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.PrimaryButton(func() string {
				if st.busy.Get() {
					return a.T("common.saving")
				}
				if st.editingID.Get() != "" {
					return a.T("admin.save")
				}
				return a.T("admin.create")
			}).Label("Submit provider").Disabled(st.busy.Get).OnClick(submit)
			if st.editingID.Get() != "" {
				ui.Button(func() string { return a.T("common.cancel") }).Label("Cancel provider edit").
					OnClick(func() { st.reset() })
			}
		})
	})
}

func (a *App) providerRow(p client.Provider, st *providerFormState, refreshIx *ui.Signal[int], askDelete func(*client.Provider)) {
	builtin := p.ID == "local"
	ui.Column().Style(statCard, s.Gap(6), s.MinWidth(320)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(200)).Children(func() {
				ui.Text(p.DisplayName).Style(s.FontWeight(s.Bold), s.FontSize(16))
				ui.Text(fmt.Sprintf("%s · %s", p.ID, a.providerTypeName(p.Type))).Style(smallMuted)
				if sum := providerSummary(p); sum != "" {
					ui.Text(sum).Style(smallMuted)
				}
				ui.Text(a.T("admin.providers.itemsLibraries", "items", p.ItemCount, "libs", p.LibraryCount)).Style(smallMuted)
				if !p.ConfigValid && p.ConfigError != "" {
					ui.Text(a.T("admin.providers.configInvalid", "error", p.ConfigError)).Style(errorStyle)
				}
			})
			if !builtin {
				ui.Button(func() string {
					if p.Enabled {
						return a.T("admin.providers.disable")
					}
					return a.T("admin.providers.enable")
				}).Label("Toggle " + p.DisplayName).Disabled(a.lan).OnClick(func() {
					if a.lan {
						return
					}
					want := !p.Enabled
					a.mutate(func() error {
						_, err := a.api.AdminUpdateProvider(context.Background(), p.ID, nil, nil, &want)
						return err
					}, func(err error) {
						if err != nil {
							a.toast(a.errText(err))
							return
						}
						refreshIx.Set(refreshIx.Peek() + 1)
					})
				})
				ui.Button(func() string { return a.T("admin.edit") }).Label("Edit " + p.DisplayName).Disabled(a.lan).OnClick(func() {
					st.fill(p)
				})
				ui.Button(func() string { return a.T("admin.delete") }).Label("Delete " + p.DisplayName).Disabled(a.lan).OnClick(func() {
					pr := p
					askDelete(&pr)
				})
			}
		})
	})
}

func (a *App) providerTypeName(t string) string {
	switch t {
	case "s3":
		return a.T("admin.providers.typeS3")
	case "remote_fyom":
		return a.T("admin.providers.typeRemote")
	case "local":
		return a.T("admin.providers.typeLocal")
	}
	return t
}
