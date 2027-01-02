// Package desktopui implements the fyom native desktop UI: a MyGo
// native (ui.View) frontend sharing the same /api/v1 backend as the
// Vue web UI (fyom-server). It is used only by the desktop build;
// the web build keeps serving the Vue SPA.
package desktopui

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"

	mpvplayer "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// API is the subset of the API client the native UI uses. Tests
// substitute a fake; production wires client.Client.
type API interface {
	SystemStatus(ctx context.Context) (*client.SystemStatus, error)
	Login(ctx context.Context, username, password string) (*client.LoginData, error)
	Register(ctx context.Context, username, password string) (*client.LoginData, error)
	Me(ctx context.Context) (*client.User, error)
	ChangePassword(ctx context.Context, oldPassword, newPassword string) error
	UpdatePreferences(ctx context.Context, language, audioLangs, subtitleLangs string) (*client.User, error)
	OIDCConfig(ctx context.Context) (*client.OIDCConfig, error)
	ListMedia(ctx context.Context, p client.ListParams) (*client.MediaList, error)
	ActiveImportJobs(ctx context.Context) ([]client.ImportJob, error)
	ListByStatus(ctx context.Context, status string, page, pageSize int, libraryID string) (*client.MediaList, error)
	Genres(ctx context.Context, p client.ListParams) ([]string, error)
	ContinueWatching(ctx context.Context) ([]client.MediaItem, error)
	ContinueWatchingForShow(ctx context.Context, showID string) ([]client.MediaItem, error)
	ExchangeOIDC(ctx context.Context, code string) (*client.LoginData, error)
	NativeOIDCStart(ctx context.Context, redirectURI string) (*client.NativeOIDCStart, error)
	NativeOIDCExchange(ctx context.Context, code, state string) (*client.LoginData, error)
	MediaDetail(ctx context.Context, id string) (*client.MediaItem, error)
	Episodes(ctx context.Context, showID string) ([]client.MediaItem, error)
	Libraries(ctx context.Context) ([]client.Library, error)
	SetStatus(ctx context.Context, id, status string) error
	GetProgress(ctx context.Context, id string) (*client.Progress, error)
	SetProgress(ctx context.Context, id string, p client.Progress) error
	ExternalPlayers(ctx context.Context) ([]client.ExternalPlayer, error)
	ExternalPlay(ctx context.Context, id, player string) (*client.ExternalPlayResult, error)
	FetchBytes(ctx context.Context, rawurl string) ([]byte, error)
	SetToken(token string)
	Logout()
	// Admin surface (all RequireAdmin on the backend).
	AdminStats(ctx context.Context) (*client.AdminStats, error)
	AdminImportJobs(ctx context.Context, page, limit int) (*client.ImportJobList, error)
	AdminSettings(ctx context.Context) (map[string]string, error)
	UpdateAdminSettings(ctx context.Context, values map[string]string) error
	AdminMedia(ctx context.Context, p client.AdminMediaParams) (*client.AdminMediaList, error)
	AdminDeleteMedia(ctx context.Context, id string) error
	AdminMissing(ctx context.Context, page, limit int, libraryID string) (*client.MissingList, error)
	AdminDeleteMissing(ctx context.Context, libraryID string) error
	AdminLibraries(ctx context.Context) ([]client.AdminLibrary, error)
	AdminCreateLibrary(ctx context.Context, in client.LibraryInput) (*client.AdminLibrary, error)
	AdminUpdateLibrary(ctx context.Context, id string, fields map[string]string) (*client.AdminLibrary, error)
	AdminDeleteLibrary(ctx context.Context, id string) error
	AdminDeleteLibraryItems(ctx context.Context, id string) error
	AdminCheckMissing(ctx context.Context, id string) (int, error)
	TriggerImport(ctx context.Context, sourcePath, providerID, libraryID string) (*client.ImportResponse, error)
	GetJob(ctx context.Context, jobID string) (*client.ImportJob, error)
	AdminProviders(ctx context.Context) ([]client.Provider, error)
	AdminCreateProvider(ctx context.Context, id, typ, displayName string, config map[string]any, enabled bool) (*client.Provider, error)
	AdminUpdateProvider(ctx context.Context, id string, displayName *string, config map[string]any, enabled *bool) (*client.Provider, error)
	AdminDeleteProvider(ctx context.Context, id string) error
	AdminPermissions(ctx context.Context) ([]client.PermissionEntry, error)
	AdminSetPermission(ctx context.Context, userID, libraryID string, canView bool) error
	AdminSetPermissionsBatch(ctx context.Context, updates []client.PermissionUpdate) error
	AdminUsers(ctx context.Context) ([]client.AdminUser, error)
	AdminCreateUser(ctx context.Context, in client.AdminUserCreate) (*client.AdminUser, error)
	AdminUpdateUser(ctx context.Context, id string, in client.AdminUserUpdate) (*client.AdminUser, error)
	AdminResetUserPassword(ctx context.Context, id, password string) error
	AdminDeleteUser(ctx context.Context, id string) error
}

var _ API = (*client.Client)(nil)

// App is the native desktop application state. Views run once and
// follow these signals.
type App struct {
	api    API
	store  TokenStore
	prefs  PreferencesStore
	router *ui.Router
	// onPlayerOpen, when set, is told of each embedded player as it
	// opens (tests observe the live mpv instance through it).
	onPlayerOpen func(*mpvplayer.Player)
	// playerAudioOutput overrides mpv's "ao" option for the embedded
	// player. Empty keeps the platform default; tests set "null".
	playerAudioOutput string
	images            *imageCache

	mu      sync.Mutex
	started bool
	win     *mygo.Window

	pendingUser    *client.User
	pendingJob     *client.ImportJob
	pendingJobID   string
	pendingMissing int
	resolver       PlaybackResolver

	// LAN client state. lan is set when the app talks to a saved
	// remote server; server and tokenKey identify it; connErr reports
	// an unreachable server and onManageServers opens the server list.
	lan             bool
	server          Server
	tokenKey        string
	connErr         *ui.Signal[string]
	onManageServers func()

	oidcWaiting   *ui.Signal[bool]
	fullscreenSig *ui.Signal[bool]
	// playerFullscreen keeps the viewer's fullscreen choice across
	// episodes: the next player page restores it.
	playerFullscreen bool
	screen           screenOps
	// tv lays the app out for a television and its remote; mediaSession
	// brings the remote's media keys, where the platform has them.
	tv               bool
	mediaSession     MediaSession
	oidcStart        *client.NativeOIDCStart
	oidcState        string
	oidcServer       *http.Server
	oidcCloseOnce    *sync.Once
	oidcTimeoutStop  func()
	locale           *ui.Signal[string]
	libraryDensity   *ui.Signal[string]
	libraryView      *ui.Signal[string]
	seasonsExpanded  *ui.Signal[bool]
	showCast         *ui.Signal[bool]
	sidebarCollapsed *ui.Signal[bool]
	user             *ui.Signal[*client.User]
	booted           *ui.Signal[bool]
	system           *ui.Signal[*client.SystemStatus]
	authMode         *ui.Signal[string] // "login" or "register"
	authNotice       *ui.Signal[string] // shown on the login form after registration
	authExpired      *ui.Signal[string] // i18n key for an expired-session login notice
	authUser         *ui.Signal[string] // username to prefill on the login form
	oidc             *ui.Signal[*client.OIDCConfig]

	// writeClipboard and shareLink carry the player's stream address to
	// another app; tests replace them.
	writeClipboard func(string) error
	shareLink      func(string) error
}

// NewApp builds the native app over an API client and token store
// (nil store selects an in-memory one).
func NewApp(api API, store TokenStore) *App {
	if store == nil {
		store = &MemoryTokenStore{}
	}
	prefs := &MemoryPreferencesStore{}
	return &App{
		api:              api,
		store:            store,
		prefs:            prefs,
		tokenKey:         LocalServerID,
		router:           ui.NewRouter("/"),
		images:           newImageCache(),
		locale:           ui.NewSignal("en"),
		libraryDensity:   ui.NewSignal(normalizeLibraryDensity(prefs.Load().LibraryDensity)),
		libraryView:      ui.NewSignal(normalizeLibraryView(prefs.Load().LibraryView)),
		seasonsExpanded:  ui.NewSignal(!prefs.Load().SeasonsCollapsed),
		showCast:         ui.NewSignal(!prefs.Load().CastHidden),
		sidebarCollapsed: ui.NewSignal(prefs.Load().SidebarCollapsed),
		user:             ui.NewSignal[*client.User](nil),
		booted:           ui.NewSignal(false),
		system:           ui.NewSignal[*client.SystemStatus](nil),
		authMode:         ui.NewSignal("login"),
		authNotice:       ui.NewSignal(""),
		authExpired:      ui.NewSignal(""),
		authUser:         ui.NewSignal(""),
		oidc:             ui.NewSignal[*client.OIDCConfig](nil),
		oidcWaiting:      ui.NewSignal(false),
		fullscreenSig:    ui.NewSignal(false),
		connErr:          ui.NewSignal(""),
		screen:           defaultScreenOps(),
		writeClipboard: func(text string) error {
			mygo.Clipboard.WriteText(text)
			return nil
		},
		shareLink: func(address string) error {
			return mygo.Share(mygo.ShareOptions{URL: address})
		},
	}
}

// SetPreferencesStore selects where native UI preferences are read and
// saved. A nil store restores in-memory defaults.
func (a *App) SetPreferencesStore(store PreferencesStore) {
	if store == nil {
		store = &MemoryPreferencesStore{}
	}
	a.prefs = store
	a.libraryDensity.Set(normalizeLibraryDensity(store.Load().LibraryDensity))
	a.libraryView.Set(normalizeLibraryView(store.Load().LibraryView))
	a.seasonsExpanded.Set(!store.Load().SeasonsCollapsed)
	a.showCast.Set(!store.Load().CastHidden)
	a.sidebarCollapsed.Set(store.Load().SidebarCollapsed)
}

// LibraryDensity returns the persisted media-grid density.
func (a *App) LibraryDensity() string { return a.libraryDensity.Peek() }

// setLibraryDensity updates the grid and saves the preference. Invalid
// values fall back to comfortable. Save failures keep the in-session
// choice; the next successful save persists it.
func (a *App) setLibraryDensity(density string) {
	density = normalizeLibraryDensity(density)
	if a.libraryDensity.Peek() == density {
		return
	}
	a.libraryDensity.Set(density)
	a.saveLibraryDensity(density)
}

func (a *App) saveLibraryDensity(density string) {
	if a.prefs == nil {
		return
	}
	prefs := a.prefs.Load()
	prefs.LibraryDensity = density
	_ = a.prefs.Save(prefs)
}

// LibraryView returns the persisted library layout.
func (a *App) LibraryView() string { return a.libraryView.Peek() }

// setLibraryView updates the library layout and saves the preference.
// Invalid values fall back to grid.
func (a *App) setLibraryView(view string) {
	view = normalizeLibraryView(view)
	if a.libraryView.Peek() == view {
		return
	}
	a.libraryView.Set(view)
	a.saveLibraryView(view)
}

func (a *App) saveLibraryView(view string) {
	if a.prefs == nil {
		return
	}
	prefs := a.prefs.Load()
	prefs.LibraryView = view
	_ = a.prefs.Save(prefs)
}

// SeasonsExpanded reports whether TV show pages expand every season
// by default.
func (a *App) SeasonsExpanded() bool { return a.seasonsExpanded.Peek() }

// setSeasonsExpanded updates the default season expansion and saves it.
func (a *App) setSeasonsExpanded(expanded bool) {
	if a.seasonsExpanded.Peek() == expanded {
		return
	}
	a.seasonsExpanded.Set(expanded)
	a.saveSeasonsExpanded(expanded)
}

func (a *App) saveSeasonsExpanded(expanded bool) {
	if a.prefs == nil {
		return
	}
	prefs := a.prefs.Load()
	prefs.SeasonsCollapsed = !expanded
	_ = a.prefs.Save(prefs)
}

// ShowCast reports whether media detail pages show the cast list.
func (a *App) ShowCast() bool { return a.showCast.Peek() }

// setShowCast updates cast visibility on detail pages and saves it.
func (a *App) setShowCast(show bool) {
	if a.showCast.Peek() == show {
		return
	}
	a.showCast.Set(show)
	a.saveShowCast(show)
}

func (a *App) saveShowCast(show bool) {
	if a.prefs == nil {
		return
	}
	prefs := a.prefs.Load()
	prefs.CastHidden = !show
	_ = a.prefs.Save(prefs)
}

// SidebarCollapsed reports whether the desktop sidebar is hidden.
func (a *App) SidebarCollapsed() bool { return a.sidebarCollapsed.Peek() }

// setSidebarCollapsed hides or shows the desktop sidebar and saves the
// choice for the next launch.
func (a *App) setSidebarCollapsed(collapsed bool) {
	if a.sidebarCollapsed.Peek() == collapsed {
		return
	}
	a.sidebarCollapsed.Set(collapsed)
	a.saveSidebarCollapsed(collapsed)
}

func (a *App) saveSidebarCollapsed(collapsed bool) {
	if a.prefs == nil {
		return
	}
	prefs := a.prefs.Load()
	prefs.SidebarCollapsed = collapsed
	_ = a.prefs.Save(prefs)
}

// NewLocalApp builds the desktop app for the embedded standalone
// runtime. It stays a full administrator (unlike a remote LAN client)
// and keeps the historical local session-token key.
func NewLocalApp(api API, store TokenStore, resolver PlaybackResolver) *App {
	a := NewApp(api, store)
	a.server = Server{ID: LocalServerID}
	a.tokenKey = LocalServerID
	a.resolver = resolver
	return a
}

// NewRemoteApp builds the native app for a saved LAN server: the API
// client talks to server.URL over HTTP, playback resolves server
// streams, and session tokens are stored under the server's id.
func NewRemoteApp(api *client.Client, store TokenStore, server Server) *App {
	return newLANApp(api, store, server, &remoteResolver{api: api})
}

// newLANApp builds a LAN app over any API implementation (tests use a
// fake; production goes through NewRemoteApp).
func newLANApp(api API, store TokenStore, server Server, resolver PlaybackResolver) *App {
	a := NewApp(api, store)
	a.lan = true
	a.server = server
	a.tokenKey = server.ID
	a.resolver = resolver
	return a
}

// SetManageServersHook wires the action behind "change server" links.
func (a *App) SetManageServersHook(fn func()) { a.onManageServers = fn }

func (a *App) canManageServers() bool { return a.onManageServers != nil }

func (a *App) serverName() string {
	if a.server.ID == LocalServerID {
		return a.T("servers.localName")
	}
	return a.server.DisplayName()
}

func (a *App) serverDetail() string {
	if a.server.ID == LocalServerID {
		return a.T("servers.localBadge")
	}
	return a.server.URL
}

// manageServers opens the server list when the LAN shell provides one.
func (a *App) manageServers() {
	if a.onManageServers != nil {
		a.onManageServers()
	}
}

// BindWindow records the host window (for fullscreen in the player).
func (a *App) BindWindow(win *mygo.Window) {
	a.mu.Lock()
	a.win = win
	a.mu.Unlock()
	// The window's own fullscreen (a desktop's green button, a window
	// manager key) keeps the player's controls in step.
	win.OnEnterFullScreen(func() { a.fullscreenSig.Set(true) })
	win.OnLeaveFullScreen(func() { a.fullscreenSig.Set(false) })
}

// playerChromeHidden reports whether the shell chrome (sidebar and
// toolbar) stays out of the way: on the play route the video fills
// the whole window, windowed or fullscreen (immersive playback; the
// player page has its own back button and Esc handling).
func (a *App) playerChromeHidden() bool {
	return strings.HasPrefix(a.router.Path(), "/play/")
}

// Window returns the bound host window, or nil in tests.
func (a *App) Window() *mygo.Window {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.win
}

// PlaybackResolver resolves a media item to a playable source
// (absolute local path or presigned URL) inside the desktop
// process. Wired by the desktop shell; nil falls back to the
// item's streamed URL only.
type PlaybackResolver interface {
	ResolvePlaybackSource(ctx context.Context, itemID string) (string, error)
	ResolveSubtitleFiles(ctx context.Context, itemID string) ([]client.SubtitleFile, error)
}

// SetPlaybackResolver wires the embedded-player source resolver.
func (a *App) SetPlaybackResolver(r PlaybackResolver) { a.resolver = r }

type externalPlaybackLauncher interface {
	LaunchExternal(ctx context.Context, itemID string) error
}

// externalPlay launches on the desktop client. A remote server cannot
// launch a program on this machine, so LAN sessions use their resolver
// instead of the host-only HTTP endpoint used by the local runtime.
func (a *App) externalPlay(ctx context.Context, itemID string) error {
	if a.lan {
		if launcher, ok := a.resolver.(externalPlaybackLauncher); ok {
			return launcher.LaunchExternal(ctx, itemID)
		}
	}
	_, err := a.api.ExternalPlay(ctx, itemID, "")
	return err
}

// User returns the current signed-in user (nil when anonymous).
func (a *App) User() *client.User { return a.user.Peek() }

// View is the window's native root view.
func (a *App) View() {
	if a.tv {
		useTV()
	}
	a.start()
	ui.Dynamic(func() {
		a.locale.Get() // re-render strings on language change
		switch {
		case !a.booted.Get():
			a.centered(func() {
				ui.Text(func() string { return a.T("common.loading") }).Style(muted)
			})
		case a.connErr.Get() != "":
			a.connectionErrorView()
		case a.user.Get() == nil:
			a.authView()
		case a.tv:
			a.tvShell()
		default:
			a.shellView()
		}
	})
}

func (a *App) start() {
	a.mu.Lock()
	if a.started {
		a.mu.Unlock()
		return
	}
	a.started = true
	a.mu.Unlock()

	post := ui.Current().Post
	systemLocale := ui.Current().Locale()
	go func() {
		ctx := context.Background()
		sys, sysErr := a.api.SystemStatus(ctx)
		var me *client.User
		var bootErr error
		var expired bool
		if sysErr != nil && a.lan {
			bootErr = sysErr
		}
		if tok := a.store.Get(a.tokenKey); tok != "" {
			a.api.SetToken(tok)
			if u, err := a.api.Me(ctx); err == nil {
				me = u
			} else if a.lan && !isUnauthorized(err) {
				// An unreachable server must not throw the session
				// away; only a rejected token does.
				bootErr = err
			} else {
				a.api.Logout()
				a.store.Clear(a.tokenKey)
				expired = isUnauthorized(err)
			}
		}
		if me == nil && bootErr == nil && a.apiTokenEmpty() {
			// Guest probe: no token; middleware injects the guest
			// identity when guest browsing is enabled.
			if u, err := a.api.Me(ctx); err == nil {
				me = u
			}
		}
		var oidc *client.OIDCConfig
		if bootErr == nil {
			oidc, _ = a.api.OIDCConfig(ctx)
		}
		post(func() {
			if bootErr != nil {
				a.connErr.Set(a.connErrorText(bootErr))
			}
			if expired {
				a.authExpired.Set("auth.sessionExpiredNotice")
			}
			if sysErr == nil {
				a.system.Set(sys)
			}
			if me != nil {
				a.user.Set(me)
				a.applyLocale(me, sys, systemLocale)
			} else if sys != nil {
				a.applyLocale(nil, sys, systemLocale)
			}
			if oidc != nil {
				a.oidc.Set(oidc)
			}
			a.booted.Set(true)
		})
	}()
}

// isUnauthorized reports whether err is an HTTP 401 from the API.
func isUnauthorized(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized
}

func (a *App) apiTokenEmpty() bool {
	c, ok := a.api.(*client.Client)
	return !ok || c.Token() == ""
}

func (a *App) applyLocale(user *client.User, sys *client.SystemStatus, systemLocale string) {
	loc := ""
	if user != nil && user.PreferredLanguage != "" {
		loc = user.PreferredLanguage
	} else if sys != nil && sys.DefaultLocale != "" {
		loc = sys.DefaultLocale
	} else {
		loc = systemLocale
	}
	a.locale.Set(NormalizeLocale(loc))
}

// onLogin records a fresh session and lands on Home.
func (a *App) onLogin(data *client.LoginData) {
	if data == nil {
		return
	}
	if tok := data.EffectiveToken(); tok != "" {
		a.store.Set(a.tokenKey, tok)
	}
	a.authNotice.Set("")
	a.authExpired.Set("")
	if data.User != nil {
		a.user.Set(data.User)
		if data.User.PreferredLanguage != "" {
			a.locale.Set(NormalizeLocale(data.User.PreferredLanguage))
		}
	}
	a.router.Replace("/")
}

// logout clears the session and returns to the login screen.
func (a *App) logout() {
	a.api.Logout()
	a.store.Clear(a.tokenKey)
	if u := a.user.Peek(); u != nil {
		a.authUser.Set(u.Username)
	}
	a.user.Set(nil)
	a.authMode.Set("login")
	a.authNotice.Set("")
	a.authExpired.Set("")
}

// expireSession ends a running session after the server rejected it.
func (a *App) expireSession() {
	key := "auth.sessionExpiredNotice"
	if u := a.user.Peek(); u != nil {
		if u.Role == "guest" {
			key = "auth.guestSessionEndedNotice"
		} else if u.Username != "" {
			a.authUser.Set(u.Username)
		}
	}
	a.api.Logout()
	a.store.Clear(a.tokenKey)
	a.user.Set(nil)
	a.authMode.Set("login")
	a.authNotice.Set("")
	a.authExpired.Set(key)
}

// expireOnUnauthorized ends the session when a signed-in API call is
// rejected with 401. Credential validation errors (e.g. a wrong current
// password on change-password) are not session expiry.
func (a *App) expireOnUnauthorized(err error) bool {
	if err == nil || a.user.Peek() == nil {
		return false
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnauthorized {
		return false
	}
	if apiErr.Code == "invalid_credentials" {
		return false
	}
	a.expireSession()
	return true
}

var errSessionExpired = errors.New("session expired")

// mutate runs work on a goroutine and delivers its error on the UI
// thread via done.
func (a *App) mutate(work func() error, done func(error)) {
	post := ui.Current().Post
	go func() {
		err := work()
		post(func() {
			if a.expireOnUnauthorized(err) {
				// Keep callers on the error path (no success side
				// effects) while suppressing stale inline errors.
				done(errSessionExpired)
				return
			}
			done(err)
		})
	}()
}

// toast shows a transient message (must run on the UI thread).
func (a *App) toast(msg string) {
	if msg == "" {
		return
	}
	if c := ui.Current(); c != nil {
		c.Toast(msg)
	}
}

var (
	fill         = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	titleStyle   = s.Of(s.FontSize(26), s.FontWeight(s.Bold))
	sectionStyle = s.Of(s.FontSize(17), s.FontWeight(s.Bold), s.Padding(8, 0, 0))
	muted        = s.TextColor(s.Palette.TextMuted)
	smallMuted   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	errorStyle   = s.Of(s.TextColor(s.Palette.Danger), s.FontSize(13))
	sideBarStyle = s.Of(s.Width(208), s.Padding(16, 0), s.Background(s.Palette.Surface), s.NoShrink(true))
	sideTitle    = s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.Padding(4, 20, 10))
)

func (a *App) centered(body func()) {
	if a.tv {
		// A form is taller than the window once the keyboard is up.
		ui.ScrollView().Style(fill).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinHeight(s.Percent(100)), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.Padding(tvEdgeY, tvEdgeX)).Children(body)
		})
		return
	}
	ui.Column().Style(fill, s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(16)).Children(body)
}

// openOnTap opens a grid item on the first touch: the grid's own
// activation gesture is a double click, which a phone does not have.
// picked is the grid's selection signal; it is cleared after opening so
// the next tap on the same item fires again.
func (a *App) openOnTap(picked *ui.Signal[string], open func(string)) {
	ui.Watch(picked.Get, func(id, _ string) {
		if id == "" || !compactNow() {
			return
		}
		picked.Set("")
		open(id)
	})
}

// shellView is the signed-in layout. Wide windows keep the sidebar and
// toolbar; narrow ones (phones) get a top bar with a back button and a
// bottom tab bar instead.
func (a *App) shellView() {
	ui.Row().Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Show(func() bool { return !a.compact() && !a.playerChromeHidden() && !a.sidebarCollapsed.Get() }, func() {
			a.sidebar()
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Show(func() bool { return !a.playerChromeHidden() }, func() {
				ui.Show(a.compact, func() {
					a.mobileHeader()
				}, func() {
					ui.Toolbar(func() {
						a.sidebarToggle()
						ui.BackButton(a.router)
						ui.ForwardButton(a.router)
						ui.Text(a.router.Title).Style(s.FontWeight(s.Bold))
						ui.Spacer()
						if u := a.user.Peek(); u != nil && u.IsAdmin() {
							ui.Text(func() string { return a.T("nav.admin") }).Style(smallMuted)
						}
					}).Label("Navigation")
				})
			})
			a.router.View(a.page)
			ui.Show(func() bool { return a.compact() && !a.playerChromeHidden() && !a.bottomBarHidden() }, func() {
				a.mobileTabBar()
			})
		})
	})
}

func (a *App) sidebarToggle() {
	label := func() string {
		if a.sidebarCollapsed.Get() {
			return a.T("nav.expandSidebar")
		}
		return a.T("nav.collapseSidebar")
	}
	ui.Button("").Label(label).Tooltip(label).Style(s.Padding(6, 8)).
		OnClick(func() { a.setSidebarCollapsed(!a.sidebarCollapsed.Peek()) }).
		Children(func() { ui.Icon(iconSidebar).Style(s.Width(16), s.Height(16)) })
}

func (a *App) sidebar() {
	page := ui.NewSignal(sidebarPage(ui.Untrack(a.router.Path)))
	ui.Watch(a.router.Path, func(path, _ string) { page.Set(sidebarPage(path)) })
	ui.Watch(page.Get, func(p, _ string) {
		if p != "" && sidebarPage(ui.Untrack(a.router.Path)) != p {
			a.router.Push(p)
		}
	})
	ui.Column().Style(sideBarStyle).Children(func() {
		ui.Text("fyom").Style(sideTitle)
		ui.Sidebar(page, func() {
			ui.SidebarItem("/", nil, a.T("nav.home"))
			ui.SidebarItem("/library", nil, a.T("nav.library"))
			ui.SidebarItem("/profile", nil, a.T("nav.profile"))
			if u := a.user.Get(); u != nil && u.IsAdmin() {
				ui.SidebarSection(a.T("admin.title"), ui.NewSignal(true), func() {
					ui.SidebarItem("/admin/libraries", nil, a.T("admin.libraries"))
					ui.SidebarItem("/admin/users", nil, a.T("admin.users"))
					ui.SidebarItem("/admin/media", nil, a.T("admin.media"))
					ui.SidebarItem("/admin/missing", nil, a.T("admin.missing"))
					ui.SidebarItem("/admin/permissions", nil, a.T("admin.permissions"))
					ui.SidebarItem("/admin/providers", nil, a.T("admin.providers"))
					ui.SidebarItem("/admin/system", nil, a.T("admin.system"))
					ui.SidebarItem("/admin/settings", nil, a.T("admin.settings"))
				})
			}
		}).Label("Pages").Style(s.Grow(1))
	})
}

func sidebarPage(path string) string {
	switch {
	case path == "/":
		return "/"
	case strings.HasPrefix(path, "/library") || strings.HasPrefix(path, "/media/") || strings.HasPrefix(path, "/play/"):
		return "/library"
	case path == "/profile":
		return "/profile"
	case strings.HasPrefix(path, "/admin"):
		return path
	}
	return ""
}

// page dispatches routed pages.
func (a *App) page(r *ui.Route) {
	if strings.HasPrefix(r.Path(), "/admin") {
		if u := a.user.Peek(); u == nil || !u.IsAdmin() {
			r.Title(a.T("admin.title"))
			a.adminGuardPage()
			return
		}
	}
	switch {
	case r.Match("/"):
		r.Title(a.T("nav.home"))
		if a.tv {
			a.tvDashboardPage()
			return
		}
		a.dashboardPage()
	case r.Match("/library"):
		r.Title(a.T("nav.library"))
		a.libraryPage()
	case r.Match("/media/{id}"):
		r.Title(a.T("detail.title"))
		a.detailPage(r.Param("id"))
	case r.Match("/play/{id}"):
		r.Title(a.T("player.title"))
		// The player closes its libmpv instance when the page is left.
		// Keeping the page would restore that closed instance on Forward
		// and show the unavailable fallback instead of playing again.
		r.KeepAlive(false)
		a.playerPage(r.Param("id"))
	case r.Match("/profile"):
		r.Title(a.T("nav.profile"))
		a.profilePage()
	case r.Match("/admin"):
		r.Title(a.T("admin.title"))
		a.adminPage()
	case r.Match("/admin/libraries"):
		r.Title(a.T("admin.libraries"))
		a.adminLibrariesPage()
	case r.Match("/admin/users"):
		r.Title(a.T("admin.users"))
		a.adminUsersPage()
	case r.Match("/admin/media"):
		r.Title(a.T("admin.media"))
		a.adminMediaPage()
	case r.Match("/admin/missing"):
		r.Title(a.T("admin.missing"))
		a.adminMissingPage()
	case r.Match("/admin/permissions"):
		r.Title(a.T("admin.permissions"))
		a.adminPermissionsPage()
	case r.Match("/admin/providers"):
		r.Title(a.T("admin.providers"))
		a.adminProvidersPage()
	case r.Match("/admin/system"):
		r.Title(a.T("admin.system"))
		a.adminSystemPage()
	case r.Match("/admin/settings"):
		r.Title(a.T("admin.settings"))
		a.adminSettingsPage()
	default:
		ui.Column().Style(a.pagePad()).Children(func() {
			ui.Text("404").Style(titleStyle)
			ui.Link(a.T("nav.home"), "/").Style(tapTarget())
		})
	}
}

// openMedia navigates to an item's detail page.
func (a *App) openMedia(id string) { a.router.Push("/media/" + id) }
