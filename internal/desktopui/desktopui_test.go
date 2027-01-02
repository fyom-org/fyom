package desktopui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type fakeAPI struct {
	API
	mu            sync.Mutex
	token         string
	settingsSaved map[string]string
	createdLib    *client.LibraryInput
	permSet       *client.PermissionUpdate
	guestEnabled  bool
	guestOK       bool
	audioPref     string
	subtitlePref  string
	extPlayID     string
	oidcEnabled   bool
	oidcRedirect  string
	// fetchBytes, when set, serves image bytes per URL (hero tests).
	fetchBytes func(url string) ([]byte, error)
	// items, when set, replace fakeItems in list responses.
	items           []client.MediaItem
	activeJobs      []client.ImportJob
	activeJobsCalls int
	// continueItems, when set, replace the Continue Watching response.
	continueItems []client.MediaItem
	// showContinueItems, when set, replace the show-scoped Continue Watching response.
	showContinueItems []client.MediaItem

	// counters for the admin mutations the remote-admin tests observe
	libraryDeletes, libraryItemDeletes, checkMissing, imports int
	providerUpdates, providerDeletes                          int
	mediaDeletes, missingDeletes                              int
	permBatch                                                 int
}

func (f *fakeAPI) SetToken(t string) { f.token = t }
func (f *fakeAPI) Logout()           { f.token = "" }

func (f *fakeAPI) SystemStatus(context.Context) (*client.SystemStatus, error) {
	return &client.SystemStatus{
		Initialized: true, AllowRegistration: true, GuestEnabled: f.guestEnabled, DefaultLocale: "en",
		SupportedLocales: []string{"en", "zh", "ja"},
	}, nil
}

func (f *fakeAPI) Me(context.Context) (*client.User, error) {
	if f.guestOK {
		return &client.User{ID: "guest", Username: "guest", Role: "guest"}, nil
	}
	return nil, &client.APIError{Status: 401, Code: "guest_disabled", Message: "guest disabled"}
}

func (f *fakeAPI) OIDCConfig(context.Context) (*client.OIDCConfig, error) {
	return &client.OIDCConfig{Enabled: f.oidcEnabled, DisplayName: "SSO"}, nil
}
func (f *fakeAPI) NativeOIDCStart(_ context.Context, redirectURI string) (*client.NativeOIDCStart, error) {
	f.oidcRedirect = redirectURI
	return &client.NativeOIDCStart{AuthURL: "https://idp.example/authorize", State: "test-state", ExpiresIn: 300}, nil
}
func (f *fakeAPI) NativeOIDCExchange(_ context.Context, code, state string) (*client.LoginData, error) {
	if code != "abc" || state != "test-state" {
		return nil, &client.APIError{Status: 401, Code: "unauthorized"}
	}
	f.token = "tok-oidc"
	return &client.LoginData{
		AccessToken: "tok-oidc", TokenType: "Bearer",
		User: &client.User{ID: "u1", Username: "alice", Role: "user"},
	}, nil
}

func fakeItems() []client.MediaItem {
	return []client.MediaItem{
		{ID: "m1", Type: "movie", Title: "Film One", Year: new(2024), PosterURL: new("/poster/m1"), UserStatus: "watching"},
		{ID: "m2", Type: "show", Title: "Series Two", Year: new(2023)},
	}
}

func (f *fakeAPI) Login(_ context.Context, username, password string) (*client.LoginData, error) {
	if username == "alice" && password == "secret" {
		f.token = "tok-1"
		return &client.LoginData{
			AccessToken: "tok-1", TokenType: "Bearer",
			User: &client.User{ID: "u1", Username: "alice", Role: "user"},
		}, nil
	}
	if username == "admin" && password == "secret1" {
		f.token = "tok-admin"
		return &client.LoginData{
			AccessToken: "tok-admin", TokenType: "Bearer",
			User: &client.User{ID: "u0", Username: "admin", Role: "admin"},
		}, nil
	}
	return nil, &client.APIError{Status: 401, Code: "invalid_credentials", Message: "bad credentials"}
}

func (f *fakeAPI) Register(ctx context.Context, username, password string) (*client.LoginData, error) {
	if username == "newbie" && password == "secret2" {
		f.token = "tok-reg"
		return &client.LoginData{
			AccessToken: "tok-reg", TokenType: "Bearer",
			User: &client.User{ID: "u9", Username: "newbie", Role: "user"},
		}, nil
	}
	return f.Login(ctx, username, password)
}

func (f *fakeAPI) ListMedia(_ context.Context, p client.ListParams) (*client.MediaList, error) {
	f.mu.Lock()
	items := f.items
	f.mu.Unlock()
	if items == nil {
		items = fakeItems()
	}
	return &client.MediaList{Items: items, Total: len(items), Page: p.Page, PageSize: libraryPageSize}, nil
}

func (f *fakeAPI) appendItem(item client.MediaItem) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items = append(f.items, item)
}

func (f *fakeAPI) setActiveJobs(jobs []client.ImportJob) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.activeJobs = jobs
}

func (f *fakeAPI) activeImportPolls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.activeJobsCalls
}

func (f *fakeAPI) ListByStatus(context.Context, string, int, int, string) (*client.MediaList, error) {
	return &client.MediaList{}, nil
}

func (f *fakeAPI) ActiveImportJobs(context.Context) ([]client.ImportJob, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.activeJobsCalls++
	return f.activeJobs, nil
}

func (f *fakeAPI) Genres(context.Context, client.ListParams) ([]string, error) {
	return []string{"Drama"}, nil
}

func (f *fakeAPI) ContinueWatching(context.Context) ([]client.MediaItem, error) {
	if f.continueItems != nil {
		return f.continueItems, nil
	}
	items := fakeItems()
	items[0].Position = 30
	items[0].Duration = new(600)
	return items[:1], nil
}

func (f *fakeAPI) ContinueWatchingForShow(ctx context.Context, showID string) ([]client.MediaItem, error) {
	if f.showContinueItems != nil {
		return f.showContinueItems, nil
	}
	items, err := f.ContinueWatching(ctx)
	if err != nil {
		return nil, err
	}
	var out []client.MediaItem
	for _, item := range items {
		if item.ShowID == showID {
			out = append(out, item)
		}
	}
	return out, nil
}

func (f *fakeAPI) MediaDetail(_ context.Context, id string) (*client.MediaItem, error) {
	if id == "ep1" || id == "ep2" {
		ep := 1
		if id == "ep2" {
			ep = 2
		}
		return &client.MediaItem{
			ID: id, Type: "episode", Title: "Episode " + string(rune('0'+ep)),
			ParentID: "show1", Season: new(1), Episode: new(ep),
		}, nil
	}
	if id == "show1" {
		return &client.MediaItem{ID: "show1", Type: "show", Title: "Series One", Year: new(2023)}, nil
	}
	for _, m := range fakeItems() {
		if m.ID == id {
			m.Overview = "A film about things."
			m.BackdropURL = new("/backdrop/m1")
			m.LogoURL = new("/logo/m1")
			m.Tagline = "A tagline."
			m.MPAA = "PG-13"
			m.UserRating = new(4.5)
			m.Genres = []string{"Drama"}
			m.Actors = []client.Actor{{Name: "Ada Lovelace", Role: "Lead", Type: "Actor"}}
			m.Versions = []client.MediaVersion{{ID: "m1", Label: "1080p", IsDefault: true}}
			return &m, nil
		}
	}
	return nil, &client.APIError{Status: 404, Code: "resource_not_found"}
}

func (f *fakeAPI) GetProgress(context.Context, string) (*client.Progress, error) {
	return &client.Progress{Position: 30, Duration: 600}, nil
}

func (f *fakeAPI) ExternalPlayers(context.Context) ([]client.ExternalPlayer, error) {
	return []client.ExternalPlayer{{ID: "mpv", Found: true}}, nil
}

func (f *fakeAPI) Episodes(_ context.Context, showID string) ([]client.MediaItem, error) {
	if showID != "show1" {
		return nil, nil
	}
	return []client.MediaItem{
		{ID: "ep1", Type: "episode", Title: "Episode 1", Season: new(1), Episode: new(1)},
		{ID: "ep2", Type: "episode", Title: "Episode 2", Season: new(1), Episode: new(2)},
	}, nil
}
func (f *fakeAPI) Libraries(context.Context) ([]client.Library, error)        { return nil, nil }
func (f *fakeAPI) SetStatus(context.Context, string, string) error            { return nil }
func (f *fakeAPI) SetProgress(context.Context, string, client.Progress) error { return nil }
func (f *fakeAPI) GetProgress2(context.Context, string) (*client.Progress, error) {
	return &client.Progress{}, nil
}
func (f *fakeAPI) ExternalPlay(_ context.Context, id, _ string) (*client.ExternalPlayResult, error) {
	f.extPlayID = id
	return &client.ExternalPlayResult{Launched: true, Player: "mpv"}, nil
}
func (f *fakeAPI) ChangePassword(context.Context, string, string) error { return nil }
func (f *fakeAPI) UpdatePreferences(_ context.Context, lang, audioLangs, subtitleLangs string) (*client.User, error) {
	f.audioPref = audioLangs
	f.subtitlePref = subtitleLangs
	id, username, role := "u1", "alice", "user"
	if f.token == "tok-admin" {
		id, username, role = "u0", "admin", "admin"
	}
	return &client.User{ID: id, Username: username, Role: role, PreferredLanguage: lang, PreferredAudioLangs: audioLangs, PreferredSubtitleLangs: subtitleLangs}, nil
}
func (f *fakeAPI) FetchBytes(_ context.Context, url string) ([]byte, error) {
	if f.fetchBytes != nil {
		return f.fetchBytes(url)
	}
	return nil, &client.APIError{Status: 404, Message: "no poster in test"}
}

func (f *fakeAPI) AdminStats(context.Context) (*client.AdminStats, error) {
	st := &client.AdminStats{Storage: map[string]int{}}
	st.Library.TotalItems = 2
	st.Library.Movies = 1
	st.Library.Shows = 1
	st.Providers.Total = 1
	st.Providers.Enabled = 1
	st.Users.Total = 2
	st.Users.Admins = 1
	st.Imports.Total = 1
	st.Imports.Done = 1
	return st, nil
}
func (f *fakeAPI) AdminImportJobs(context.Context, int, int) (*client.ImportJobList, error) {
	return &client.ImportJobList{Items: []client.ImportJob{{ID: "j1", Status: "done", SourcePath: "/media/movies", DoneItems: 2, TotalItems: 2}}, Total: 1}, nil
}
func (f *fakeAPI) AdminSettings(context.Context) (map[string]string, error) {
	return map[string]string{"allow_registration": "true", "default_locale": "en", "guest_enabled": "false", "oidc_enabled": "false"}, nil
}
func (f *fakeAPI) UpdateAdminSettings(_ context.Context, values map[string]string) error {
	f.settingsSaved = values
	return nil
}
func (f *fakeAPI) AdminLibraries(context.Context) ([]client.AdminLibrary, error) {
	return []client.AdminLibrary{{Library: client.Library{ID: "l1", Name: "Movies", Type: "movie", ProviderID: "local", SourcePath: "/media/movies", ItemCount: 1}, MissingCount: 0}}, nil
}
func (f *fakeAPI) AdminCreateLibrary(_ context.Context, in client.LibraryInput) (*client.AdminLibrary, error) {
	f.createdLib = &in
	return &client.AdminLibrary{Library: client.Library{ID: "l2", Name: in.Name}}, nil
}
func (f *fakeAPI) AdminUpdateLibrary(context.Context, string, map[string]string) (*client.AdminLibrary, error) {
	return &client.AdminLibrary{}, nil
}
func (f *fakeAPI) AdminDeleteLibrary(context.Context, string) error { f.libraryDeletes++; return nil }
func (f *fakeAPI) AdminDeleteLibraryItems(context.Context, string) error {
	f.libraryItemDeletes++
	return nil
}
func (f *fakeAPI) AdminCheckMissing(context.Context, string) (int, error) {
	f.checkMissing++
	return 0, nil
}
func (f *fakeAPI) TriggerImport(context.Context, string, string, string) (*client.ImportResponse, error) {
	f.imports++
	return &client.ImportResponse{JobID: "j1", Status: "queued"}, nil
}
func (f *fakeAPI) GetJob(context.Context, string) (*client.ImportJob, error) {
	return &client.ImportJob{ID: "j1", Status: "done", DoneItems: 2, TotalItems: 2}, nil
}
func (f *fakeAPI) AdminProviders(context.Context) ([]client.Provider, error) {
	return []client.Provider{{ID: "local", Type: "local", DisplayName: "Local disk", Config: "{}", Enabled: true, ConfigValid: true}}, nil
}
func (f *fakeAPI) AdminCreateProvider(context.Context, string, string, string, map[string]any, bool) (*client.Provider, error) {
	return &client.Provider{}, nil
}
func (f *fakeAPI) AdminUpdateProvider(context.Context, string, *string, map[string]any, *bool) (*client.Provider, error) {
	f.providerUpdates++
	return &client.Provider{}, nil
}
func (f *fakeAPI) AdminDeleteProvider(context.Context, string) error { f.providerDeletes++; return nil }
func (f *fakeAPI) AdminMedia(_ context.Context, p client.AdminMediaParams) (*client.AdminMediaList, error) {
	items := []client.AdminMediaItem{
		{ID: "m1", Type: "movie", Title: "Film One", Year: 2024, LibraryID: "l1"},
		{ID: "m2", Type: "show", Title: "Series Two", Year: 2023, LibraryID: "l1",
			Episodes: []client.AdminMediaItem{{ID: "e1", Type: "episode", Title: "Pilot", Season: new(1), Episode: new(1)}}},
	}
	return &client.AdminMediaList{Items: items, Total: 2, Page: p.Page, Limit: 30, TotalPages: 1}, nil
}
func (f *fakeAPI) AdminDeleteMedia(context.Context, string) error { f.mediaDeletes++; return nil }
func (f *fakeAPI) AdminMissing(context.Context, int, int, string) (*client.MissingList, error) {
	return &client.MissingList{Items: nil, Total: 0, Page: 1, Limit: 100}, nil
}
func (f *fakeAPI) AdminDeleteMissing(context.Context, string) error { f.missingDeletes++; return nil }
func (f *fakeAPI) AdminPermissions(context.Context) ([]client.PermissionEntry, error) {
	return []client.PermissionEntry{
		{UserID: "u1", Username: "alice", Role: "user", LibraryID: "l1", LibraryName: "Movies", CanView: false},
		{UserID: "u0", Username: "admin", Role: "admin", LibraryID: "l1", LibraryName: "Movies", CanView: false},
	}, nil
}
func (f *fakeAPI) AdminSetPermission(_ context.Context, userID, libraryID string, canView bool) error {
	f.permSet = &client.PermissionUpdate{UserID: userID, LibraryID: libraryID, CanView: canView}
	return nil
}
func (f *fakeAPI) AdminSetPermissionsBatch(context.Context, []client.PermissionUpdate) error {
	f.permBatch++
	return nil
}
func (f *fakeAPI) AdminUsers(context.Context) ([]client.AdminUser, error) {
	return []client.AdminUser{
		{ID: "u0", Username: "admin", Role: "admin", Current: true, CreatedAt: "2026-01-01T00:00:00Z"},
		{ID: "u1", Username: "alice", Role: "user", CreatedAt: "2026-01-02T00:00:00Z"},
		{ID: "guest", Username: "guest", Role: "guest", Disabled: true, CreatedAt: "2026-01-01T00:00:00Z"},
	}, nil
}
func (f *fakeAPI) AdminCreateUser(context.Context, client.AdminUserCreate) (*client.AdminUser, error) {
	return &client.AdminUser{ID: "u9", Username: "newbie", Role: "user"}, nil
}
func (f *fakeAPI) AdminUpdateUser(_ context.Context, id string, in client.AdminUserUpdate) (*client.AdminUser, error) {
	return &client.AdminUser{ID: id, Username: "alice", Role: in.Role, Disabled: in.Disabled}, nil
}
func (f *fakeAPI) AdminResetUserPassword(context.Context, string, string) error { return nil }
func (f *fakeAPI) AdminDeleteUser(context.Context, string) error                { return nil }

type fakeResolver struct {
	src  string
	err  error
	subs []client.SubtitleFile
}

func (f fakeResolver) ResolvePlaybackSource(context.Context, string) (string, error) {
	return f.src, f.err
}

func (f fakeResolver) ResolveSubtitleFiles(context.Context, string) ([]client.SubtitleFile, error) {
	return f.subs, nil
}

func TestPlayerEmbeddedUnavailableFallsBackToExternal(t *testing.T) {
	app := newTestApp()
	app.SetPlaybackResolver(fakeResolver{err: errors.New("boom")})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForText(t, tt, "Open external player")
	waitForText(t, tt, "The built-in player is unavailable for this item. Open it in your external player instead.")
}

func waitForText(t *testing.T, tt *ui.Tester, want string) {
	t.Helper()
	for i := 0; i != 200; i++ {
		if tt.HasText(want) {
			return
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for text %q; texts=%q", want, tt.Texts())
}

func newTestApp() *App {
	return silenceEmbeddedAudio(NewApp(&fakeAPI{}, &MemoryTokenStore{}))
}

// silenceEmbeddedAudio routes mpv's audio output to the null device so
// real-player tests exercise decoding and tracks without making sound.
func silenceEmbeddedAudio(app *App) *App {
	app.playerAudioOutput = "null"
	return app
}

func TestRegisterReturnsToLoginWithNotice(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	waitForText(t, tt, "Sign in")
	if err := tt.Click("Register"); err != nil {
		t.Fatalf("open register: %v", err)
	}
	waitForText(t, tt, "Create your account")
	for label, value := range map[string]string{
		"Username":         "newbie",
		"Password":         "secret2",
		"Confirm password": "secret2",
	} {
		if err := tt.Focus(label); err != nil {
			t.Fatalf("focus %s: %v", label, err)
		}
		tt.Type(value)
	}
	if err := tt.Click("Create account"); err != nil {
		t.Fatalf("submit register: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Account created successfully. Please sign in.")
	if app.User() != nil {
		t.Fatalf("registration must not sign in, got %+v", app.User())
	}
	// The username is prefilled: submitting the empty password reports a
	// missing password, not a missing username.
	if err := tt.Click("Sign in"); err != nil {
		t.Fatalf("submit login: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "Password is required.")
	if tt.HasText("Username is required.") {
		t.Errorf("username was not prefilled after registration; texts=%q", tt.Texts())
	}
}

func TestLoginRejectsBadCredentials(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 900, 700)
	waitForText(t, tt, "Sign in")
	if err := tt.Focus("Username"); err != nil {
		t.Fatal(err)
	}
	tt.Type("alice")
	if err := tt.Focus("Password"); err != nil {
		t.Fatal(err)
	}
	tt.Type("wrong-password")
	if err := tt.Click("Sign in"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "Incorrect username or password.")
	if app.User() != nil {
		t.Fatalf("user must stay anonymous, got %+v", app.User())
	}
}

func TestMovieDetailShowsCast(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/m1")
	waitForText(t, tt, "A film about things.")
	settle(tt, 90)
	for range 12 {
		if actor, ok := tt.AccessNamed("Ada Lovelace"); ok && !actor.Bounds.Empty() {
			break
		}
		tt.Scroll(ui.Point{X: 600, Y: 500}, 0, 500)
		settle(tt, 2)
	}
	for _, label := range []string{"Cast", "Ada Lovelace", "Lead"} {
		access, ok := tt.AccessNamed(label)
		if !ok || access.Bounds.Empty() {
			t.Fatalf("%q is not visible: bounds=%+v ok=%v texts=%q", label, access.Bounds, ok, tt.Texts())
		}
	}
}

func TestLoginFlowShowsDashboardAndDetail(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	waitForText(t, tt, "Sign in")
	if err := tt.Focus("Username"); err != nil {
		t.Fatal(err)
	}
	tt.Type("alice")
	if err := tt.Focus("Password"); err != nil {
		t.Fatal(err)
	}
	tt.Type("secret")
	if err := tt.Click("Sign in"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "Continue watching")
	if app.User() == nil || app.User().Username != "alice" {
		t.Fatalf("expected alice signed in, got %+v", app.User())
	}
	waitForText(t, tt, "Film One")
	// Let the route transition settle: mid-transition the incoming
	// page is covered by the outgoing one for hit-testing.
	settle(tt, 90)
	// The continue card opens the detail page like the web UI; playback
	// starts from the detail page.
	if err := tt.Click("Continue Film One"); err != nil {
		t.Fatalf("continue button: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "A film about things.")
	settle(tt, 90) // let the route transition finish before clicking
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click primary Play: %v texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Open external player")
	settle(tt, 90)
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("close player fallback: %v (texts=%q)", err, tt.Texts())
	}
	settle(tt, 90)
	waitForText(t, tt, "A film about things.")
}

func loginAs(t *testing.T, tt *ui.Tester, username, password string) {
	t.Helper()
	waitForText(t, tt, "Sign in")
	if err := tt.Focus("Username"); err != nil {
		t.Fatal(err)
	}
	tt.Type(username)
	if err := tt.Focus("Password"); err != nil {
		t.Fatal(err)
	}
	tt.Type(password)
	if err := tt.Click("Sign in"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "Continue watching")
}

// settle advances enough frames for route transitions to finish.
func settle(tt *ui.Tester, frames int) {
	for i := 0; i < frames; i++ {
		tt.Frame()
	}
}

func waitFor(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	for i := 0; i != 200; i++ {
		if cond() {
			return
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; texts=%q", what, tt.Texts())
}

func clickWithScroll(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for _, dy := range []float32{0, -800, 800, -1600, 1600, -2400} {
		if dy != 0 {
			tt.Scroll(ui.Point{X: 600, Y: 500}, 0, dy)
			tt.Frame()
		}
		if err := tt.Click(label); err == nil {
			return
		}
	}
	t.Fatalf("could not click %q after scrolling; texts=%q", label, tt.Texts())
}

func TestAdminSettingsSaveAndGuard(t *testing.T) {
	fake := &fakeAPI{}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1100, 1600)
	loginAs(t, tt, "admin", "secret1")
	waitForText(t, tt, "Administration")

	app.router.Push("/admin/settings")
	waitForText(t, tt, "Allow registration")
	settle(tt, 90) // let the route transition finish before clicking
	if err := tt.Click("Allow registration"); err != nil {
		t.Fatalf("toggle allow registration: %v texts=%q", err, tt.Texts())
	}
	clickWithScroll(t, tt, "Save settings")
	waitFor(t, tt, "settings saved with allow_registration=false", func() bool {
		return fake.settingsSaved != nil && fake.settingsSaved["allow_registration"] == "false"
	})

	app.router.Push("/admin/system")
	waitForText(t, tt, "Library items")
	waitForText(t, tt, "/media/movies")

	app.router.Push("/admin/libraries")
	waitForText(t, tt, "New library")
	settle(tt, 90)
	if err := tt.Focus("Library name"); err != nil {
		t.Fatalf("focus library name: %v texts=%q", err, tt.Texts())
	}
	tt.Type("New Lib")
	if err := tt.Focus("Source path"); err != nil {
		t.Fatalf("focus source path: %v texts=%q", err, tt.Texts())
	}
	tt.Type("/media/new")
	clickWithScroll(t, tt, "Submit library")
	waitFor(t, tt, "library created", func() bool {
		return fake.createdLib != nil && fake.createdLib.Name == "New Lib" && fake.createdLib.SourcePath == "/media/new"
	})

	app.router.Push("/admin/permissions")
	waitForText(t, tt, "alice")
	settle(tt, 90)
	clickWithScroll(t, tt, "Movies")
	waitFor(t, tt, "permission update sent", func() bool {
		return fake.permSet != nil && fake.permSet.CanView && fake.permSet.LibraryID == "l1"
	})

	app.router.Push("/admin/missing")
	waitForText(t, tt, "No missing items.")

	app.router.Push("/admin/providers")
	waitForText(t, tt, "Local disk")

	app.router.Push("/admin/media")
	waitForText(t, tt, "Film One")
}

func TestAdminGuardBlocksNonAdmin(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/admin/settings")
	waitForText(t, tt, "Administrator privileges are required.")
}

func TestNativeOIDCLoginFlow(t *testing.T) {
	fake := &fakeAPI{oidcEnabled: true}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 900, 760)
	waitForText(t, tt, "Continue with SSO")
	if err := tt.Click("SSO sign in"); err != nil {
		t.Fatalf("click SSO: %v texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Waiting for the browser to finish sign-in…")
	waitFor(t, tt, "loopback start called", func() bool { return fake.oidcRedirect != "" })

	callback, err := url.Parse(fake.oidcRedirect)
	if err != nil {
		t.Fatal(err)
	}
	q := callback.Query()
	q.Set("code", "abc")
	q.Set("state", "test-state")
	callback.RawQuery = q.Encode()
	resp, err := http.Get(callback.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	waitForText(t, tt, "Continue watching")
	if app.User() == nil || app.User().Username != "alice" {
		t.Fatalf("expected alice signed in via OIDC, got %+v", app.User())
	}
}

func TestGuestBrowseFromLogin(t *testing.T) {
	fake := &fakeAPI{guestEnabled: true}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 900, 700)
	waitForText(t, tt, "Continue as guest")
	fake.guestOK = true
	if err := tt.Click("Continue as guest"); err != nil {
		t.Fatalf("continue as guest: %v texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Continue watching")
	if app.User() == nil || !app.User().IsGuest() {
		t.Fatalf("expected guest user, got %+v", app.User())
	}
}

func TestGuestButtonHiddenWhenDisabled(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 900, 700)
	waitForText(t, tt, "Sign in")
	for i := 0; i != 30; i++ {
		tt.Frame()
	}
	if tt.HasText("Continue as guest") {
		t.Fatalf("guest button must be hidden when guest browsing is disabled; texts=%q", tt.Texts())
	}
}

func TestProfileLanguagePreferencesSave(t *testing.T) {
	fake := &fakeAPI{}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Preferred audio languages")
	if err := tt.Focus("Preferred audio languages"); err != nil {
		t.Fatalf("focus audio langs: %v texts=%q", err, tt.Texts())
	}
	tt.Type("ja, en")
	if err := tt.Focus("Preferred subtitle languages"); err != nil {
		t.Fatalf("focus subtitle langs: %v texts=%q", err, tt.Texts())
	}
	tt.Type("zh, ja")
	clickWithScroll(t, tt, "Save preferences")
	waitFor(t, tt, "track prefs saved", func() bool { return fake.audioPref == "ja, en" && fake.subtitlePref == "zh, ja" })
}

func TestProfileAdminRetainsAdminNavigationAfterPreferencesSave(t *testing.T) {
	fake := &fakeAPI{}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 800)
	loginAs(t, tt, "admin", "secret1")
	waitForText(t, tt, "Administration")
	app.router.Push("/profile")
	waitForText(t, tt, "Preferred audio languages")
	if err := tt.Focus("Preferred audio languages"); err != nil {
		t.Fatalf("focus audio langs: %v texts=%q", err, tt.Texts())
	}
	tt.Type("ja")
	clickWithScroll(t, tt, "Save preferences")
	waitFor(t, tt, "admin preferences saved", func() bool {
		return fake.audioPref == "ja" && app.User() != nil && app.User().IsAdmin()
	})
	settle(tt, 2)
	if !tt.HasText("Administration") {
		t.Fatalf("admin navigation disappeared after saving preferences; texts=%q", tt.Texts())
	}
}

func TestDetailClearStatusMatchesWeb(t *testing.T) {
	api := &statusAPI{fakeAPI: &fakeAPI{}}
	app := NewApp(api, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/m1")
	waitForText(t, tt, "Status:")
	waitForText(t, tt, "Clear")
	statusRect, ok := tt.Find("Status")
	if !ok {
		t.Fatalf("Status control not found; texts=%q", tt.Texts())
	}
	clearRect, ok := tt.Find("Clear")
	if !ok {
		t.Fatalf("Clear button not found; texts=%q", tt.Texts())
	}
	if diff := (statusRect.Y + statusRect.H/2) - (clearRect.Y + clearRect.H/2); diff < -6 || diff > 6 {
		t.Errorf("Clear is not on the Status row: status=%+v clear=%+v", statusRect, clearRect)
	}
	if clearRect.X <= statusRect.X {
		t.Errorf("Clear is not after Status on the row: status=%+v clear=%+v", statusRect, clearRect)
	}
	if tt.HasText("None") {
		t.Fatalf("detail status still offers None; texts=%q", tt.Texts())
	}
	clickWithScroll(t, tt, "Clear")
	waitFor(t, tt, "clear sets status to none", func() bool { return api.saved() == "none" })
	waitForText(t, tt, "Mark as:")
	if tt.HasText("Clear") {
		t.Fatalf("Clear stayed visible after clearing status; texts=%q", tt.Texts())
	}
}

func TestShowDetailExternalPlayResolvesEpisode(t *testing.T) {
	fake := &fakeAPI{}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/show1")
	waitForText(t, tt, "Play with external player")
	clickWithScroll(t, tt, "Play with external player")
	waitFor(t, tt, "external play targets first episode", func() bool { return fake.extPlayID == "ep1" })
}

func TestShowDetailResumeUsesShowScopedContinueWatching(t *testing.T) {
	home := make([]client.MediaItem, 20)
	for i := range home {
		home[i] = client.MediaItem{ID: "movie-" + string(rune('a'+i)), Type: "movie", Title: "Film"}
	}
	fake := &fakeAPI{
		continueItems: home,
		showContinueItems: []client.MediaItem{{
			ID: "ep2", Type: "episode", Title: "Episode 2", ShowID: "show1",
		}},
	}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/show1")
	waitForText(t, tt, "Play with external player")
	clickWithScroll(t, tt, "Play with external player")
	waitFor(t, tt, "external play resumes the show episode", func() bool { return fake.extPlayID == "ep2" })
}

func solidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The immersive hero serves the backdrop, poster, and title logo;
// once the logo bitmap lands it replaces the fallback title text.
func TestDetailHeroLogoAndBackdrop(t *testing.T) {
	red := solidPNG(t, 32, 32, color.RGBA{R: 255, A: 255})
	blue := solidPNG(t, 8, 12, color.RGBA{B: 255, A: 255})
	// Logo-sized source (downscaled to 720px by the image cache, then
	// fit into 360x110 without upscaling).
	green := solidPNG(t, 720, 360, color.RGBA{G: 255, A: 255})
	fake := &fakeAPI{fetchBytes: func(url string) ([]byte, error) {
		switch {
		case strings.Contains(url, "backdrop"):
			return red, nil
		case strings.Contains(url, "logo"):
			return green, nil
		default:
			return blue, nil
		}
	}}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/m1")
	waitForText(t, tt, "A tagline.")
	waitForText(t, tt, "2024 · Movies · PG-13 · ☆ 4.5")
	// Title text is the logo fallback until the bitmap arrives.
	waitForText(t, tt, "Film One")
	waitFor(t, tt, "logo replaces title", func() bool { return !tt.HasText("Film One") })
	settle(tt, 30)

	img := tt.Image()
	count := func(x0, y0, x1, y1 int, match func(color.RGBA) bool) int {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if match(img.RGBAAt(x, y)) {
					n++
				}
			}
		}
		return n
	}
	// Backdrop red under the dark scrim fills the hero's top band.
	if n := count(260, 60, 950, 280, func(c color.RGBA) bool { return c.R > 90 && c.G < 90 && c.B < 90 }); n < 1000 {
		t.Errorf("backdrop pixels in hero top = %d, want >1000", n)
	}
	// Poster blue in its box at the hero's bottom-left.
	if n := count(240, 200, 460, 480, func(c color.RGBA) bool { return c.B > 90 && c.R < 90 && c.G < 90 }); n < 1000 {
		t.Errorf("poster pixels = %d, want >1000", n)
	}
	// Logo green in the meta column next to the poster (anywhere in
	// the hero's right portion).
	if n := count(400, 40, 980, 480, func(c color.RGBA) bool { return c.G > 90 && c.R < 90 && c.B < 90 }); n < 500 {
		t.Errorf("logo pixels = %d, want >500", n)
	}
}

// The detail backdrop fills the whole content viewport, like the web's
// fixed .backdrop, and stays fixed behind the content while it scrolls.
func TestDetailBackdropFillsViewportAndStaysFixed(t *testing.T) {
	red := solidPNG(t, 32, 32, color.RGBA{R: 255, A: 255})
	blue := solidPNG(t, 32, 32, color.RGBA{B: 255, A: 255})
	fake := &fakeAPI{fetchBytes: func(url string) ([]byte, error) {
		if strings.Contains(url, "backdrop") {
			return red, nil
		}
		return blue, nil
	}}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/m1")
	waitForText(t, tt, "A tagline.")
	settle(tt, 60)

	redPixels := func(img *image.RGBA, x0, y0, x1, y1 int) int {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				if int(c.R) > int(c.G)+10 && int(c.R) > int(c.B)+10 {
					n++
				}
			}
		}
		return n
	}
	// Below the old 430px hero band the backdrop is still visible,
	// fading toward the page background.
	if n := redPixels(tt.Image(), 300, 480, 950, 600); n < 1000 {
		t.Errorf("backdrop pixels below the hero band = %d, want >1000", n)
	}
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 300)
	settle(tt, 30)
	if n := redPixels(tt.Image(), 300, 480, 950, 600); n < 1000 {
		t.Errorf("backdrop pixels after scrolling = %d, want the backdrop to stay fixed", n)
	}
}

// Without image bytes (404s), the hero falls back to plain title text
// and the page stays usable.
func TestDetailHeroLogoFallbackOnFetchFailure(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/m1")
	waitForText(t, tt, "Film One")
	waitForText(t, tt, "Play with external player")
	settle(tt, 60)
	if !tt.HasText("Film One") {
		t.Fatalf("title fallback missing after failed logo fetch; texts=%q", tt.Texts())
	}
}

// The play route hides the shell chrome (sidebar and toolbar) so the
// video is immersive even windowed, not only in fullscreen.
func TestPlayerRouteHidesShellChrome(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForText(t, tt, "Open external player")
	settle(tt, 90)
	for _, gone := range []string{"Navigation", "fyom"} {
		if tt.HasText(gone) {
			t.Errorf("shell chrome text %q still visible on play route; texts=%q", gone, tt.Texts())
		}
	}
}

func TestSidebarOmitsUsernameAndSignOut(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	if tt.HasText("Sign out") {
		t.Fatalf("sidebar still shows Sign out; texts=%q", tt.Texts())
	}
	if tt.HasText("alice") {
		t.Fatalf("sidebar still shows the signed-in username; texts=%q", tt.Texts())
	}

	app.router.Push("/profile")
	waitForText(t, tt, "Sign out")
	waitForText(t, tt, "alice")
}
